package replacement

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/uptrace/bun"

	"raid-website/internal/attendance"
	"raid-website/internal/audit"
	"raid-website/internal/character"
	"raid-website/internal/loot"
	"raid-website/internal/player"
	"raid-website/internal/raid"
	"raid-website/internal/raidcorrection"
	"raid-website/internal/raidsignup"
	"raid-website/internal/validation"
)

var (
	ErrRequestNotFound = errors.New("replacement request not found")
	ErrRequestForbidden = errors.New("replacement request permission denied")
	ErrRequestConflict = errors.New("replacement request conflicts with current raid state")
	ErrRequestExpired = errors.New("replacement request expired; raid lead must decide")
	ErrRequestInvalid = errors.New("invalid replacement request")
	ErrRequestRaidState = errors.New("raid is no longer active")
	ErrRequestHasLoot = errors.New("target seat has unwithdrawn loot")
)

const RequestResponseWindow = 5 * time.Minute

// RequestStatus is the persisted state of a single candidate invitation.
// A pending request never reserves a raid seat; only an accepted request does.
type RequestStatus string

const (
	// RequestPending waits for the selected candidate's response.
	RequestPending RequestStatus = "PENDING"
	// RequestAssigned means the candidate was moved into the target attendance row.
	RequestAssigned RequestStatus = "ASSIGNED"
	RequestDeclined RequestStatus = "DECLINED"
	// RequestLeadDecision marks a request whose five-minute response window expired.
	RequestLeadDecision RequestStatus = "LEAD_DECISION"
	RequestCancelled RequestStatus = "CANCELLED"
	RequestSuperseded RequestStatus = "SUPERSEDED"
)

// Request stores both sides of the proposed change as immutable identity snapshots.
// Keeping player and character IDs here lets the service detect stale seats before
// applying a change, even if the visible roster has since been edited.
type Request struct {
	bun.BaseModel `bun:"table:replacement_requests,alias:replacement_request"`
	ID int64 `bun:"id,pk,autoincrement" json:"id"`
	RaidID int64 `bun:"raid_id,notnull" json:"raid_id"`
	TargetAttendanceID int64 `bun:"target_attendance_id,notnull" json:"target_attendance_id"`
	TargetPlayerID int64 `bun:"target_player_id,notnull" json:"target_player_id"`
	TargetCharacterID int64 `bun:"target_character_id,notnull" json:"target_character_id"`
	CandidatePlayerID int64 `bun:"candidate_player_id,notnull" json:"candidate_player_id"`
	CandidateCharacterID int64 `bun:"candidate_character_id,notnull" json:"candidate_character_id"`
	CandidateSpec string `bun:"candidate_spec,notnull" json:"candidate_spec"`
	CandidateRole validation.AttendanceRole `bun:"candidate_role,notnull" json:"candidate_role"`
	Status RequestStatus `bun:"status,notnull" json:"status"`
	RequestedAt time.Time `bun:"requested_at,notnull" json:"requested_at"`
	ExpiresAt time.Time `bun:"expires_at,notnull" json:"expires_at"`
	RespondedAt *time.Time `bun:"responded_at" json:"responded_at"`
	DecisionByPlayerID *int64 `bun:"decision_by_player_id" json:"decision_by_player_id"`
	DecisionNote string `bun:"decision_note,notnull,default:''" json:"decision_note"`
	CreatedByPlayerID int64 `bun:"created_by_player_id,notnull" json:"created_by_player_id"`
	CreatedAt time.Time `bun:"created_at,notnull" json:"created_at"`
	UpdatedAt time.Time `bun:"updated_at,notnull" json:"updated_at"`

	RaidName string `bun:",scanonly" json:"raid_name,omitempty"`
	TargetPlayerName string `bun:",scanonly" json:"target_player_name,omitempty"`
	CandidatePlayerName string `bun:",scanonly" json:"candidate_player_name,omitempty"`
	TargetCharacterName string `bun:",scanonly" json:"target_character_name,omitempty"`
	CandidateCharacterName string `bun:",scanonly" json:"candidate_character_name,omitempty"`
}

// RequestService coordinates replacement state, roster corrections and audit writes.
// All operations that can change request or attendance state use one database transaction.
type RequestService struct {
	db bun.IDB
	now func() time.Time
}

func NewRequestService(db bun.IDB) *RequestService {
	return &RequestService{db: db, now: func() time.Time { return time.Now().UTC() }}
}

// WithClock returns a copy using a supplied clock. Tests use this to exercise
// the expiry boundary without sleeping or depending on wall-clock timing.
func (s *RequestService) WithClock(now func() time.Time) *RequestService {
	if now == nil {
		return s
	}
	return &RequestService{db: s.db, now: now}
}

func activeRaid(rd *raid.Raid) bool {
	return rd != nil && rd.ArchivedAt == nil &&
		(rd.Status == validation.RaidStatusPlanned || rd.Status == validation.RaidStatusOpen)
}

// transaction reserves SQLite's single writer before reading any state used to
// make a seat decision. The request, signup, bench, attendance and audit changes
// then commit together or are all rolled back.
func (s *RequestService) transaction(ctx context.Context, fn func(context.Context, bun.Tx) error) error {
	return s.db.RunInTx(ctx, nil, func(ctx context.Context, tx bun.Tx) error {
		// Reserve SQLite's writer before reading state that controls a seat change.
		if _, err := tx.ExecContext(ctx, "UPDATE players SET id = id WHERE id = -1"); err != nil {
			return err
		}
		if err := loot.NewRepo(tx).ReserveWriter(ctx); err != nil {
			return err
		}
		return fn(ctx, tx)
	})
}

func requestAudit(ctx context.Context, tx bun.IDB, actor int64, action string, before, after any, reason string) error {
	return audit.NewRepo(tx).Record(ctx, actor, "replacement_request", requestID(after, before), action, before, after, reason)
}

func requestID(after, before any) int64 {
	if row, ok := after.(*Request); ok && row.ID > 0 {
		return row.ID
	}
	if row, ok := before.(*Request); ok && row.ID > 0 {
		return row.ID
	}
	return 0
}

func loadRequest(ctx context.Context, db bun.IDB, id int64) (*Request, error) {
	row := new(Request)
	err := db.NewSelect().Model(row).Where("replacement_request.id = ?", id).Scan(ctx)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrRequestNotFound
	}
	return row, err
}

func loadRaid(ctx context.Context, db bun.IDB, raidID int64) (*raid.Raid, error) {
	rd, err := raid.NewRepo(db).Get(ctx, raidID)
	if err != nil {
		return nil, err
	}
	if !activeRaid(rd) {
		return nil, ErrRequestRaidState
	}
	return rd, nil
}

// candidateHasSpec accepts only a spec the player has actually associated with
// this character: main/second spec, a spec recorded on this raid's bench row, or
// a spec included in this raid's active signup. A class-wide possible spec alone
// is not sufficient authorization to request that character.
func candidateHasSpec(ctx context.Context, db bun.IDB, raidID, playerID, characterID int64, spec string, c *character.Character) (bool, error) {
	if spec == c.MainSpec || (c.SecondSpec != "" && spec == c.SecondSpec) {
		return true, nil
	}
	benchCount, err := db.NewSelect().TableExpr("raid_attendance").
		Where("raid_id = ?", raidID).
		Where("player_id = ?", playerID).
		Where("character_id = ?", characterID).
		Where("is_bench = TRUE").
		Where("spec = ?", spec).
		Count(ctx)
	if err != nil {
		return false, err
	}
	if benchCount > 0 {
		return true, nil
	}
	var signup struct {
		Spec string `bun:"spec"`
		Specs string `bun:"specs"`
	}
	err = db.NewSelect().TableExpr("raid_signups").
		Column("spec", "specs").
		Where("raid_id = ?", raidID).
		Where("player_id = ?", playerID).
		Where("character_id = ?", characterID).
		Where("is_withdrawn = FALSE").
		Limit(1).Scan(ctx, &signup)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	if signup.Spec == spec {
		return true, nil
	}
	var specs []string
	if signup.Specs != "" {
		if err := json.Unmarshal([]byte(signup.Specs), &specs); err != nil {
			return false, err
		}
	}
	for _, enrolledSpec := range specs {
		if enrolledSpec == spec {
			return true, nil
		}
	}
	return false, nil
}

// validateCandidate re-checks mutable candidate facts at the moment an invitation
// is created or accepted. Search results are advisory and are never trusted here.
func validateCandidate(ctx context.Context, db bun.IDB, raidID, targetAttendanceID, candidatePlayerID, candidateCharacterID int64, spec string, requiredRole validation.AttendanceRole) (*player.Player, *character.Character, error) {
	if candidatePlayerID <= 0 || candidateCharacterID <= 0 || strings.TrimSpace(spec) == "" {
		return nil, nil, ErrRequestInvalid
	}
	p, err := player.NewRepo(db).Get(ctx, candidatePlayerID)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, nil, ErrRequestInvalid
		}
		return nil, nil, err
	}
	if !p.Active || p.Username == nil || strings.TrimSpace(*p.Username) == "" {
		return nil, nil, ErrRequestInvalid
	}
	c, err := character.NewRepo(db).Get(ctx, candidateCharacterID)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, nil, ErrRequestInvalid
		}
		return nil, nil, err
	}
	if !c.Active || c.PlayerID != candidatePlayerID {
		return nil, nil, ErrRequestInvalid
	}
	eligibleSpec, err := candidateHasSpec(ctx, db, raidID, candidatePlayerID, candidateCharacterID, spec, c)
	if err != nil {
		return nil, nil, err
	}
	if !eligibleSpec {
		return nil, nil, ErrRequestInvalid
	}
	role, ok := RoleForSpec(c.Class, spec)
	if !ok || role != requiredRole {
		return nil, nil, ErrRequestInvalid
	}
	alreadyInRaid, err := db.NewSelect().TableExpr("raid_attendance").
		Where("raid_id = ?", raidID).
		Where("player_id = ?", candidatePlayerID).
		Where("is_bench = FALSE").
		Where("id <> ?", targetAttendanceID).
		Count(ctx)
	if err != nil {
		return nil, nil, err
	}
	if alreadyInRaid > 0 {
		return nil, nil, ErrRequestConflict
	}
	var declined int
	if err := db.NewSelect().TableExpr("raid_absences").ColumnExpr("COUNT(*)").
		Where("raid_id = ?", raidID).Where("player_id = ?", candidatePlayerID).
		Where("status = 'DECLINED'").Scan(ctx, &declined); err != nil {
		return nil, nil, err
	}
	if declined > 0 {
		return nil, nil, ErrRequestInvalid
	}
	return p, c, nil
}

// targetHasUnwithdrawnLoot prevents changing the owner of an attendance row while
// loot is still attributed to the outgoing player or character.
func targetHasUnwithdrawnLoot(ctx context.Context, db bun.IDB, raidID, playerID, characterID int64) (bool, error) {
	awards, err := loot.NewRepo(db).ListByRaid(ctx, raidID)
	if err != nil {
		return false, err
	}
	for _, award := range awards {
		if award.WithdrawnAt != nil {
			continue
		}
		if award.AwardedToCharacterID != nil && *award.AwardedToCharacterID == characterID {
			return true, nil
		}
		if award.AwardedToCharacterID == nil && award.AwardedToPlayerID == playerID {
			return true, nil
		}
	}
	return false, nil
}

// Create records a five-minute invitation. It deliberately leaves the roster
// untouched until Respond accepts the invitation.
func (s *RequestService) Create(ctx context.Context, actorID, raidID, targetAttendanceID, candidatePlayerID, candidateCharacterID int64, spec string) (*Request, error) {
	var created *Request
	err := s.transaction(ctx, func(ctx context.Context, tx bun.Tx) error {
		if _, err := loadRaid(ctx, tx, raidID); err != nil {
			return err
		}
		target, err := attendance.NewRepo(tx).Get(ctx, targetAttendanceID)
		if err != nil || target.RaidID != raidID || target.IsBench {
			return ErrRequestInvalid
		}
		if target.PlayerID == candidatePlayerID {
			return ErrRequestInvalid
		}
		hasLoot, err := targetHasUnwithdrawnLoot(ctx, tx, raidID, target.PlayerID, target.CharacterID)
		if err != nil {
			return err
		}
		if hasLoot {
			return ErrRequestHasLoot
		}
		if _, err := player.NewRepo(tx).Get(ctx, actorID); err != nil {
			return ErrRequestForbidden
		}
		if _, _, err := validateCandidate(ctx, tx, raidID, targetAttendanceID, candidatePlayerID, candidateCharacterID, spec, target.Role); err != nil {
			return err
		}
		activeCount, err := tx.NewSelect().TableExpr("replacement_requests").
			Where("target_attendance_id = ?", targetAttendanceID).
			Where("status IN (?)", bun.In([]string{string(RequestPending), string(RequestLeadDecision)})).
			Count(ctx)
		if err != nil {
			return err
		}
		if activeCount > 0 {
			return ErrRequestConflict
		}
		now := s.now()
		created = &Request{
			RaidID: raidID, TargetAttendanceID: targetAttendanceID,
			TargetPlayerID: target.PlayerID, TargetCharacterID: target.CharacterID,
			CandidatePlayerID: candidatePlayerID, CandidateCharacterID: candidateCharacterID,
			CandidateSpec: strings.TrimSpace(spec), CandidateRole: target.Role,
			Status: RequestPending, RequestedAt: now, ExpiresAt: now.Add(RequestResponseWindow),
			CreatedByPlayerID: actorID, CreatedAt: now, UpdatedAt: now,
		}
		if _, err := tx.NewInsert().Model(created).Exec(ctx); err != nil {
			return err
		}
		return requestAudit(ctx, tx, actorID, "request_created", nil, created, "")
	})
	return created, err
}

// expire promotes overdue requests to LEAD_DECISION and writes a system audit
// event. It is called by list endpoints as well as by response/decision paths, so
// the server—not a browser countdown—is authoritative for the deadline.
func (s *RequestService) expire(ctx context.Context, raidID *int64) error {
	return s.transaction(ctx, func(ctx context.Context, tx bun.Tx) error {
		rows := make([]Request, 0)
		q := tx.NewSelect().Model(&rows).
			Where("status = ?", RequestPending).
			Where("expires_at <= ?", s.now())
		if raidID != nil {
			q = q.Where("raid_id = ?", *raidID)
		}
		if err := q.Order("id ASC").Scan(ctx); err != nil {
			return err
		}
		for i := range rows {
			before := rows[i]
			rows[i].Status = RequestLeadDecision
			rows[i].UpdatedAt = s.now()
			if _, err := tx.NewUpdate().Model(&rows[i]).Column("status", "updated_at").WherePK().Exec(ctx); err != nil {
				return err
			}
			if err := requestAudit(ctx, tx, 0, "response_timeout", &before, &rows[i], "Fünf-Minuten-Antwortfrist abgelaufen"); err != nil {
				return err
			}
		}
		return nil
	})
}

func (s *RequestService) ListForRaid(ctx context.Context, raidID int64) ([]Request, error) {
	if err := s.expire(ctx, &raidID); err != nil {
		return nil, err
	}
	rows := make([]Request, 0)
	err := s.db.NewSelect().Model(&rows).
		ColumnExpr("replacement_request.*").
		ColumnExpr("target_player.name AS target_player_name").
		ColumnExpr("candidate_player.name AS candidate_player_name").
		ColumnExpr("target_character.name AS target_character_name").
		ColumnExpr("candidate_character.name AS candidate_character_name").
		ColumnExpr("raid.name AS raid_name").
		Join("JOIN players AS target_player ON target_player.id = replacement_request.target_player_id").
		Join("JOIN players AS candidate_player ON candidate_player.id = replacement_request.candidate_player_id").
		Join("JOIN characters AS target_character ON target_character.id = replacement_request.target_character_id").
		Join("JOIN characters AS candidate_character ON candidate_character.id = replacement_request.candidate_character_id").
		Join("JOIN raids AS raid ON raid.id = replacement_request.raid_id").
		Where("replacement_request.raid_id = ?", raidID).
		OrderExpr("replacement_request.requested_at DESC, replacement_request.id DESC").
		Scan(ctx)
	return rows, err
}

func (s *RequestService) ListMine(ctx context.Context, playerID int64) ([]Request, error) {
	if err := s.expire(ctx, nil); err != nil {
		return nil, err
	}
	rows := make([]Request, 0)
	err := s.db.NewSelect().Model(&rows).
		ColumnExpr("replacement_request.*").
		ColumnExpr("target_player.name AS target_player_name").
		ColumnExpr("candidate_player.name AS candidate_player_name").
		ColumnExpr("target_character.name AS target_character_name").
		ColumnExpr("candidate_character.name AS candidate_character_name").
		ColumnExpr("raid.name AS raid_name").
		Join("JOIN players AS target_player ON target_player.id = replacement_request.target_player_id").
		Join("JOIN players AS candidate_player ON candidate_player.id = replacement_request.candidate_player_id").
		Join("JOIN characters AS target_character ON target_character.id = replacement_request.target_character_id").
		Join("JOIN characters AS candidate_character ON candidate_character.id = replacement_request.candidate_character_id").
		Join("JOIN raids AS raid ON raid.id = replacement_request.raid_id").
		Where("replacement_request.candidate_player_id = ?", playerID).
		Where("replacement_request.status = ?", RequestPending).
		OrderExpr("replacement_request.expires_at ASC, replacement_request.id ASC").
		Scan(ctx)
	return rows, err
}

// removeCandidateBenchRows removes the invited replacement's old bench rows before
// CorrectAttendance runs its duplicate-roster validation. The caller's transaction
// keeps the bench cleanup and the final seat transfer atomic.
func removeCandidateBenchRows(ctx context.Context, tx bun.IDB, rows []attendance.Attendance, actorID int64, reason string) error {
	for i := range rows {
		if _, err := tx.ExecContext(ctx, "DELETE FROM raid_quick_add_requests WHERE attendance_id = ?", rows[i].ID); err != nil {
			return err
		}
		if _, err := tx.NewDelete().Model((*attendance.Attendance)(nil)).
			Where("id = ?", rows[i].ID).Exec(ctx); err != nil {
			return err
		}
		if err := audit.NewRepo(tx).Record(ctx, actorID, "raid_attendance", rows[i].ID, "replacement_bench_removed", &rows[i], nil, reason); err != nil {
			return err
		}
	}
	return nil
}

// Respond allows only the invited player to answer. Acceptance revalidates the
// seat and candidate, then uses raidcorrection inside the same transaction to
// transfer the seat, remove the candidate's bench row and close the request.
func (s *RequestService) Respond(ctx context.Context, playerID, requestID int64, accept bool) (*Request, error) {
	var result *Request
	expired := false
	err := s.transaction(ctx, func(ctx context.Context, tx bun.Tx) error {
		req, err := loadRequest(ctx, tx, requestID)
		if err != nil {
			return err
		}
		if req.CandidatePlayerID != playerID {
			return ErrRequestForbidden
		}
		if req.Status != RequestPending {
			return ErrRequestConflict
		}
		now := s.now()
		if !now.Before(req.ExpiresAt) {
			before := *req
			req.Status = RequestLeadDecision
			req.UpdatedAt = now
			expired = true
			if _, err := tx.NewUpdate().Model(req).Column("status", "updated_at").WherePK().Exec(ctx); err != nil {
				return err
			}
			return requestAudit(ctx, tx, 0, "response_timeout", &before, req, "Antwort nach Ablauf der Frist")
		}
		before := *req
		if !accept {
			req.Status = RequestDeclined
			req.RespondedAt = &now
			req.UpdatedAt = now
			if _, err := tx.NewUpdate().Model(req).Column("status", "responded_at", "updated_at").WherePK().Exec(ctx); err != nil {
				return err
			}
			result = req
			return requestAudit(ctx, tx, playerID, "candidate_declined", &before, req, "")
		}
		if _, err := loadRaid(ctx, tx, req.RaidID); err != nil {
			return err
		}
		target, err := attendance.NewRepo(tx).Get(ctx, req.TargetAttendanceID)
		if err != nil || target.RaidID != req.RaidID || target.IsBench ||
			target.PlayerID != req.TargetPlayerID || target.CharacterID != req.TargetCharacterID ||
			target.Role != req.CandidateRole {
			return ErrRequestConflict
		}
		candidatePlayer, candidateChar, err := validateCandidate(ctx, tx, req.RaidID, req.TargetAttendanceID, req.CandidatePlayerID, req.CandidateCharacterID, req.CandidateSpec, target.Role)
		if err != nil {
			return err
		}
		hasLoot, err := targetHasUnwithdrawnLoot(ctx, tx, req.RaidID, req.TargetPlayerID, req.TargetCharacterID)
		if err != nil {
			return err
		}
		if hasLoot {
			return ErrRequestHasLoot
		}

		bench := make([]attendance.Attendance, 0)
		if err := tx.NewSelect().Model(&bench).Where("raid_id = ?", req.RaidID).
			Where("player_id = ?", req.CandidatePlayerID).Where("is_bench = TRUE").
			Order("id ASC").Scan(ctx); err != nil {
			return err
		}
		targetBefore := *target
		// Remove matching bench rows before CorrectAttendance checks for duplicate players.
		if err := removeCandidateBenchRows(ctx, tx, bench, playerID, "Ersatzbankeintrag bei Platzübernahme entfernt"); err != nil {
			return err
		}
		// The replaced player's old signup must not become an eligible open candidate
		// after their attendance row is transferred to the accepted replacement.
		var oldSignup struct {
			ID int64 `bun:"id"`
			PlayerID int64 `bun:"player_id"`
			CharacterID int64 `bun:"character_id"`
			IsWithdrawn bool `bun:"is_withdrawn"`
		}
		signupErr := tx.NewSelect().TableExpr("raid_signups").
			Column("id", "player_id", "character_id", "is_withdrawn").
			Where("raid_id = ?", req.RaidID).
			Where("player_id = ?", req.TargetPlayerID).
			Where("character_id = ?", req.TargetCharacterID).
			Where("is_withdrawn = FALSE").
			Limit(1).Scan(ctx, &oldSignup)
		if signupErr != nil && !errors.Is(signupErr, sql.ErrNoRows) {
			return signupErr
		}
		if signupErr == nil {
			beforeSignup := oldSignup
			if _, err := tx.NewUpdate().Table("raid_signups").
				Set("is_withdrawn = TRUE").Set("updated_at = ?", now).
				Where("id = ?", oldSignup.ID).Exec(ctx); err != nil {
				return err
			}
			oldSignup.IsWithdrawn = true
			if err := audit.NewRepo(tx).Record(ctx, playerID, "raid_signup", oldSignup.ID, "replacement_withdraw", beforeSignup, oldSignup, "Spieler wurde im Raid durch einen Ersatz ersetzt"); err != nil {
				return err
			}
		}
		characterName := candidateChar.Name
		className := candidateChar.Class
		specName := req.CandidateSpec
		correction := raidcorrection.NewService(raidcorrection.NewRepo(tx))
		updatedTarget, err := correction.CorrectAttendance(
			ctx,
			req.RaidID,
			target.ID,
			playerID,
			"Ersatzplatz angenommen",
			func(row *attendance.Attendance) {
				row.PlayerID = candidatePlayer.ID
				row.CharacterID = candidateChar.ID
				row.Role = req.CandidateRole
				row.IsSubstitute = true
				row.IsBench = false
				row.LateJoin = false
				row.EarlyLeave = false
				row.Notes = ""
			},
			raidcorrection.SnapshotPatch{
				CharacterName: &characterName,
				Class: &className,
				Spec: &specName,
			},
		)
		if err != nil {
			return err
		}
		target = updatedTarget
		req.Status = RequestAssigned
		req.RespondedAt = &now
		req.UpdatedAt = now
		if _, err := tx.NewUpdate().Model(req).Column("status", "responded_at", "updated_at").WherePK().Exec(ctx); err != nil {
			return err
		}
		if err := audit.NewRepo(tx).Record(ctx, playerID, "raid_attendance", target.ID, "replacement_assigned", &targetBefore, target, "Ersatzplatz angenommen"); err != nil {
			return err
		}
		if err := requestAudit(ctx, tx, playerID, "candidate_accepted", &before, req, ""); err != nil {
			return err
		}
		result = req
		return nil
	})
	if err != nil {
		return nil, err
	}
	if expired {
		return nil, ErrRequestExpired
	}
	return result, nil
}

// canDecide is the final authorization check for escalated requests and manual
// assignments. It accepts the raid's assigned leader (including added raid
// leaders) or an administrator, not a generic raid assistant.
func (s *RequestService) canDecide(ctx context.Context, db bun.IDB, actorID, raidID int64) error {
	p, err := player.NewRepo(db).Get(ctx, actorID)
	if err != nil || !p.Active {
		return ErrRequestForbidden
	}
	if p.Role == validation.RoleAdmin {
		return nil
	}
	count, err := db.NewSelect().TableExpr("raids").
		Where("id = ?", raidID).Where("raid_leader_id = ?", actorID).Count(ctx)
	if err != nil {
		return err
	}
	if count == 0 {
		count, err = db.NewSelect().TableExpr("raid_leaders").
			Where("raid_id = ?", raidID).Where("player_id = ?", actorID).Count(ctx)
		if err != nil {
			return err
		}
	}
	if count == 0 {
		return ErrRequestForbidden
	}
	return nil
}

// Decide is the post-timeout raidlead action: cancel the invitation or supersede
// it with a new candidate and a fresh five-minute response window.
func (s *RequestService) Decide(ctx context.Context, actorID, raidID, requestID int64, action string, candidatePlayerID, candidateCharacterID int64, spec string) (*Request, error) {
	if action != "CANCEL" && action != "NEXT" {
		return nil, ErrRequestInvalid
	}
	var result *Request
	err := s.transaction(ctx, func(ctx context.Context, tx bun.Tx) error {
		if err := s.canDecide(ctx, tx, actorID, raidID); err != nil {
			return err
		}
		req, err := loadRequest(ctx, tx, requestID)
		if err != nil || req.RaidID != raidID {
			return ErrRequestNotFound
		}
		if req.Status == RequestPending && !s.now().Before(req.ExpiresAt) {
			before := *req
			req.Status = RequestLeadDecision
			req.UpdatedAt = s.now()
			if _, err := tx.NewUpdate().Model(req).Column("status", "updated_at").WherePK().Exec(ctx); err != nil {
				return err
			}
			if err := requestAudit(ctx, tx, 0, "response_timeout", &before, req, "Fünf-Minuten-Antwortfrist abgelaufen"); err != nil {
				return err
			}
		}
		if req.Status != RequestLeadDecision {
			return ErrRequestConflict
		}
		before := *req
		now := s.now()
		if action == "CANCEL" {
			req.Status = RequestCancelled
			req.DecisionByPlayerID = &actorID
			req.DecisionNote = "Raidlead hat die Ersatzanfrage beendet"
			req.UpdatedAt = now
			if _, err := tx.NewUpdate().Model(req).Column("status", "decision_by_player_id", "decision_note", "updated_at").WherePK().Exec(ctx); err != nil {
				return err
			}
			result = req
			return requestAudit(ctx, tx, actorID, "lead_cancelled", &before, req, req.DecisionNote)
		}
		if _, err := loadRaid(ctx, tx, raidID); err != nil {
			return err
		}
		target, err := attendance.NewRepo(tx).Get(ctx, req.TargetAttendanceID)
		if err != nil || target.IsBench || target.RaidID != raidID ||
			target.PlayerID != req.TargetPlayerID || target.CharacterID != req.TargetCharacterID ||
			target.Role != req.CandidateRole {
			return ErrRequestConflict
		}
		if _, _, err := validateCandidate(ctx, tx, raidID, req.TargetAttendanceID, candidatePlayerID, candidateCharacterID, spec, target.Role); err != nil {
			return err
		}
		req.Status = RequestSuperseded
		req.DecisionByPlayerID = &actorID
		req.DecisionNote = "Nächster Ersatzkandidat angefragt"
		req.UpdatedAt = now
		if _, err := tx.NewUpdate().Model(req).Column("status", "decision_by_player_id", "decision_note", "updated_at").WherePK().Exec(ctx); err != nil {
			return err
		}
		if err := requestAudit(ctx, tx, actorID, "next_candidate_selected", &before, req, req.DecisionNote); err != nil {
			return err
		}
		next := &Request{
			RaidID: raidID, TargetAttendanceID: req.TargetAttendanceID,
			TargetPlayerID: req.TargetPlayerID, TargetCharacterID: req.TargetCharacterID,
			CandidatePlayerID: candidatePlayerID, CandidateCharacterID: candidateCharacterID,
			CandidateSpec: strings.TrimSpace(spec), CandidateRole: target.Role,
			Status: RequestPending, RequestedAt: now, ExpiresAt: now.Add(RequestResponseWindow),
			CreatedByPlayerID: actorID, CreatedAt: now, UpdatedAt: now,
		}
		if _, err := tx.NewInsert().Model(next).Exec(ctx); err != nil {
			return err
		}
		result = next
		return requestAudit(ctx, tx, actorID, "next_candidate_requested", nil, next, "")
	})
	return result, err
}

// AssignManual is the fallback for directory candidates without an active website
// login. Only the raidlead/admin can perform it, and it cannot bypass a live
// candidate response window. The same seat, loot, signup and audit safeguards apply.
func (s *RequestService) AssignManual(ctx context.Context, actorID, raidID, targetAttendanceID, candidatePlayerID, candidateCharacterID int64, spec string) (*attendance.Attendance, error) {
	var assigned *attendance.Attendance
	err := s.transaction(ctx, func(ctx context.Context, tx bun.Tx) error {
		if err := s.canDecide(ctx, tx, actorID, raidID); err != nil {
			return err
		}
		if _, err := loadRaid(ctx, tx, raidID); err != nil {
			return err
		}
		target, err := attendance.NewRepo(tx).Get(ctx, targetAttendanceID)
		if err != nil || target.RaidID != raidID || target.IsBench {
			return ErrRequestInvalid
		}
		if target.PlayerID == candidatePlayerID {
			return ErrRequestInvalid
		}

		candidatePlayer, err := player.NewRepo(tx).Get(ctx, candidatePlayerID)
		if err != nil || !candidatePlayer.Active ||
			(candidatePlayer.Username != nil && strings.TrimSpace(*candidatePlayer.Username) != "") {
			return ErrRequestInvalid
		}
		candidateCharacter, err := character.NewRepo(tx).Get(ctx, candidateCharacterID)
		if err != nil || !candidateCharacter.Active || candidateCharacter.PlayerID != candidatePlayerID {
			return ErrRequestInvalid
		}
		eligibleSpec, err := candidateHasSpec(ctx, tx, raidID, candidatePlayerID, candidateCharacterID, spec, candidateCharacter)
		if err != nil {
			return err
		}
		if !eligibleSpec {
			return ErrRequestInvalid
		}
		role, ok := RoleForSpec(candidateCharacter.Class, spec)
		if !ok || role != target.Role {
			return ErrRequestInvalid
		}
		alreadyInRaid, err := tx.NewSelect().TableExpr("raid_attendance").
			Where("raid_id = ?", raidID).
			Where("player_id = ?", candidatePlayerID).
			Where("is_bench = FALSE").
			Where("id <> ?", targetAttendanceID).
			Count(ctx)
		if err != nil {
			return err
		}
		if alreadyInRaid > 0 {
			return ErrRequestConflict
		}
		var declined int
		if err := tx.NewSelect().TableExpr("raid_absences").
			ColumnExpr("COUNT(*)").
			Where("raid_id = ?", raidID).
			Where("player_id = ?", candidatePlayerID).
			Where("status = ?", raidsignup.AbsenceDeclined).
			Scan(ctx, &declined); err != nil {
			return err
		}
		if declined > 0 {
			return ErrRequestInvalid
		}
		hasLoot, err := targetHasUnwithdrawnLoot(ctx, tx, raidID, target.PlayerID, target.CharacterID)
		if err != nil {
			return err
		}
		if hasLoot {
			return ErrRequestHasLoot
		}

		// A manual assignment cannot bypass a live candidate response window.
		activeRequests := make([]Request, 0)
		if err := tx.NewSelect().Model(&activeRequests).
			Where("target_attendance_id = ?", targetAttendanceID).
			Where("status IN (?)", bun.In([]string{string(RequestPending), string(RequestLeadDecision)})).
			Order("id ASC").Scan(ctx); err != nil {
			return err
		}
		for i := range activeRequests {
			request := &activeRequests[i]
			if request.Status == RequestPending {
				if s.now().Before(request.ExpiresAt) {
					return ErrRequestConflict
				}
				beforeExpiry := *request
				request.Status = RequestLeadDecision
				request.UpdatedAt = s.now()
				if _, err := tx.NewUpdate().Model(request).
					Column("status", "updated_at").
					WherePK().Exec(ctx); err != nil {
					return err
				}
				if err := requestAudit(ctx, tx, 0, "response_timeout", &beforeExpiry, request, "Fünf-Minuten-Antwortfrist abgelaufen"); err != nil {
					return err
				}
			}
			before := *request
			request.Status = RequestCancelled
			request.DecisionByPlayerID = &actorID
			request.DecisionNote = "Raidlead hat manuell einen Kandidaten ohne Website-Login übernommen"
			request.UpdatedAt = s.now()
			if _, err := tx.NewUpdate().Model(request).
				Column("status", "decision_by_player_id", "decision_note", "updated_at").
				WherePK().Exec(ctx); err != nil {
				return err
			}
			if err := requestAudit(ctx, tx, actorID, "lead_manual_assignment", &before, request, request.DecisionNote); err != nil {
				return err
			}
		}

		bench := make([]attendance.Attendance, 0)
		if err := tx.NewSelect().Model(&bench).
			Where("raid_id = ?", raidID).
			Where("player_id = ?", candidatePlayerID).
			Where("is_bench = TRUE").
			Order("id ASC").Scan(ctx); err != nil {
			return err
		}
		targetBefore := *target
		// Clear the bench row before roster duplicate validation in CorrectAttendance.
		if err := removeCandidateBenchRows(ctx, tx, bench, actorID, "Ersatzbankeintrag bei manueller Platzübernahme entfernt"); err != nil {
			return err
		}
		var oldSignup struct {
			ID int64 `bun:"id"`
			PlayerID int64 `bun:"player_id"`
			CharacterID int64 `bun:"character_id"`
			IsWithdrawn bool `bun:"is_withdrawn"`
		}
		signupErr := tx.NewSelect().TableExpr("raid_signups").
			Column("id", "player_id", "character_id", "is_withdrawn").
			Where("raid_id = ?", raidID).
			Where("player_id = ?", target.PlayerID).
			Where("character_id = ?", target.CharacterID).
			Where("is_withdrawn = FALSE").
			Limit(1).Scan(ctx, &oldSignup)
		if signupErr != nil && !errors.Is(signupErr, sql.ErrNoRows) {
			return signupErr
		}
		if signupErr == nil {
			beforeSignup := oldSignup
			if _, err := tx.NewUpdate().Table("raid_signups").
				Set("is_withdrawn = TRUE").
				Set("updated_at = ?", s.now()).
				Where("id = ?", oldSignup.ID).Exec(ctx); err != nil {
				return err
			}
			oldSignup.IsWithdrawn = true
			if err := audit.NewRepo(tx).Record(ctx, actorID, "raid_signup", oldSignup.ID, "replacement_withdraw", beforeSignup, oldSignup, "Spieler wurde manuell durch die Raidleitung ersetzt"); err != nil {
				return err
			}
		}

		characterName := candidateCharacter.Name
		className := candidateCharacter.Class
		specName := spec
		correction := raidcorrection.NewService(raidcorrection.NewRepo(tx))
		updated, err := correction.CorrectAttendance(
			ctx,
			raidID,
			target.ID,
			actorID,
			"Manuell über die Ersatzsuche übernommen",
			func(row *attendance.Attendance) {
				row.PlayerID = candidatePlayerID
				row.CharacterID = candidateCharacterID
				row.Role = role
				row.IsSubstitute = true
				row.IsBench = false
				row.LateJoin = false
				row.EarlyLeave = false
				row.Notes = ""
			},
			raidcorrection.SnapshotPatch{
				CharacterName: &characterName,
				Class: &className,
				Spec: &specName,
			},
		)
		if err != nil {
			return err
		}
		if err := audit.NewRepo(tx).Record(ctx, actorID, "raid_attendance", updated.ID, "replacement_manual_assigned", &targetBefore, updated, "Raidleitung hat einen manuellen Kandidaten übernommen"); err != nil {
			return err
		}
		assigned = updated
		return nil
	})
	return assigned, err
}

// PlayerIDForDiscord resolves a verified Discord interaction to an active account.
// Discord IDs are never accepted as player IDs directly from the request body.
func (s *RequestService) PlayerIDForDiscord(ctx context.Context, discordUserID string) (int64, error) {
	var id int64
	err := s.db.NewSelect().TableExpr("players").
		Column("id").Where("discord_user_id = ?", strings.TrimSpace(discordUserID)).
		Where("active = TRUE").Scan(ctx, &id)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, ErrRequestForbidden
	}
	return id, err
}

func (s *RequestService) AuditLink(ctx context.Context, playerID int64, action string, before, after any) error {
	return audit.NewRepo(s.db).Record(ctx, playerID, "player", playerID, action, before, after, "")
}

func (s *RequestService) ValidateRequestID(raw string) (int64, error) {
	var id int64
	if _, err := fmt.Sscan(raw, &id); err != nil || id <= 0 {
		return 0, ErrRequestInvalid
	}
	return id, nil
}
