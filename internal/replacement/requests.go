package replacement

import (
	"context"
	"database/sql"
	"errors"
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
	"raid-website/internal/raidpermission"
	"raid-website/internal/validation"
)

var (
	ErrRequestNotFound  = errors.New("replacement request not found")
	ErrRequestForbidden = errors.New("replacement request permission denied")
	ErrRequestConflict  = errors.New("replacement request conflicts with current raid state")
	ErrRequestExpired   = errors.New("replacement request expired; raid lead must decide")
	ErrRequestInvalid   = errors.New("invalid replacement request")
	ErrRequestRaidState = errors.New("raid is no longer active")
	ErrRequestHasLoot   = errors.New("a participating roster row has unwithdrawn loot")
	ErrCandidateAbsent  = errors.New("candidate declined this raid")
)

// RequestResponseWindow is how long an invited candidate can answer (FR-13.19).
const RequestResponseWindow = 15 * time.Minute

// RequestStatus is the persisted state of a single candidate invitation.
// A pending request never reserves a raid seat; only an accepted request does.
type RequestStatus string

const (
	// RequestPending waits for the selected candidate's response.
	RequestPending RequestStatus = "PENDING"
	// RequestAssigned means the candidate was moved into the target attendance row.
	RequestAssigned RequestStatus = "ASSIGNED"
	// RequestDeclined means the candidate said no; the seat is unchanged.
	RequestDeclined RequestStatus = "DECLINED"
	// RequestLeadDecision marks a request whose 15-minute response window expired.
	RequestLeadDecision RequestStatus = "LEAD_DECISION"
	// RequestCancelled means staff ended an unanswered request.
	RequestCancelled RequestStatus = "CANCELLED"
	// RequestSuperseded means staff asked the next candidate instead.
	RequestSuperseded RequestStatus = "SUPERSEDED"
)

// Request stores both sides of the proposed change as immutable identity snapshots.
// Keeping player and character IDs here lets the service detect stale seats before
// applying a change, even if the visible roster has since been edited.
type Request struct {
	bun.BaseModel        `bun:"table:replacement_requests,alias:replacement_request"`
	ID                   int64                     `bun:"id,pk,autoincrement" json:"id"`
	RaidID               int64                     `bun:"raid_id,notnull" json:"raid_id"`
	TargetAttendanceID   int64                     `bun:"target_attendance_id,notnull" json:"target_attendance_id"`
	TargetPlayerID       int64                     `bun:"target_player_id,notnull" json:"target_player_id"`
	TargetCharacterID    int64                     `bun:"target_character_id,notnull" json:"target_character_id"`
	CandidatePlayerID    int64                     `bun:"candidate_player_id,notnull" json:"candidate_player_id"`
	CandidateCharacterID int64                     `bun:"candidate_character_id,notnull" json:"candidate_character_id"`
	CandidateSpec        string                    `bun:"candidate_spec,notnull" json:"candidate_spec"`
	CandidateRole        validation.AttendanceRole `bun:"candidate_role,notnull" json:"candidate_role"`
	Status               RequestStatus             `bun:"status,notnull" json:"status"`
	RequestedAt          time.Time                 `bun:"requested_at,notnull" json:"requested_at"`
	ExpiresAt            time.Time                 `bun:"expires_at,notnull" json:"expires_at"`
	RespondedAt          *time.Time                `bun:"responded_at" json:"responded_at"`
	DecisionByPlayerID   *int64                    `bun:"decision_by_player_id" json:"decision_by_player_id"`
	DecisionNote         string                    `bun:"decision_note,notnull,default:''" json:"decision_note"`
	CreatedByPlayerID    int64                     `bun:"created_by_player_id,notnull" json:"created_by_player_id"`
	CreatedAt            time.Time                 `bun:"created_at,notnull" json:"created_at"`
	UpdatedAt            time.Time                 `bun:"updated_at,notnull" json:"updated_at"`

	RaidName               string `bun:",scanonly" json:"raid_name,omitempty"`
	TargetPlayerName       string `bun:",scanonly" json:"target_player_name,omitempty"`
	CandidatePlayerName    string `bun:",scanonly" json:"candidate_player_name,omitempty"`
	TargetCharacterName    string `bun:",scanonly" json:"target_character_name,omitempty"`
	CandidateCharacterName string `bun:",scanonly" json:"candidate_character_name,omitempty"`
}

// RequestService coordinates replacement state, roster corrections and audit writes.
// Every write runs in one database transaction.
type RequestService struct {
	db  bun.IDB
	now func() time.Time
}

// NewRequestService returns a service on db that uses the system clock.
func NewRequestService(db bun.IDB) *RequestService {
	return &RequestService{db: db, now: func() time.Time { return time.Now().UTC() }}
}

// WithClock returns a copy using a supplied clock, so tests reach the expiry
// boundary without waiting.
func (s *RequestService) WithClock(now func() time.Time) *RequestService {
	return &RequestService{db: s.db, now: now}
}

// transaction reserves SQLite's single writer before reading any state used to
// make a seat decision, so request, attendance and audit commit or roll back together.
func (s *RequestService) transaction(ctx context.Context, fn func(context.Context, bun.Tx) error) error {
	return s.db.RunInTx(ctx, nil, func(ctx context.Context, tx bun.Tx) error {
		if err := loot.NewRepo(tx).ReserveWriter(ctx); err != nil {
			return err
		}
		return fn(ctx, tx)
	})
}

// requestAudit writes one audit entry. Snapshots keep character names but no player
// names, so the log never shows the name of an anonymised player (FR-30.4).
func requestAudit(ctx context.Context, tx bun.IDB, actor int64, action string, before, after *Request, reason string) error {
	var old any
	if before != nil {
		old = auditView(*before)
	}
	return audit.NewRepo(tx).Record(ctx, actor, "replacement_request", after.ID, action, old, auditView(*after), reason)
}

func auditView(req Request) Request {
	req.TargetPlayerName, req.CandidatePlayerName = "", ""
	return req
}

// changeStatus stores a new request status with its audit entry.
func changeStatus(ctx context.Context, tx bun.IDB, req *Request, actor int64, action, reason string, change func(*Request)) error {
	before := *req
	change(req)
	if err := updateReplacementRequest(ctx, tx, req, "status", "responded_at", "decision_by_player_id", "decision_note", "updated_at"); err != nil {
		return err
	}
	return requestAudit(ctx, tx, actor, action, &before, req, reason)
}

// expire hands an unanswered request to staff once its response window is over.
func (s *RequestService) expire(ctx context.Context, tx bun.IDB, req *Request) error {
	return changeStatus(ctx, tx, req, 0, "response_timeout", "Antwortfrist abgelaufen", func(r *Request) {
		r.Status, r.UpdatedAt = RequestLeadDecision, s.now()
	})
}

func (s *RequestService) isOverdue(req *Request) bool {
	return req.Status == RequestPending && !s.now().Before(req.ExpiresAt)
}

func requireActiveRaid(ctx context.Context, db bun.IDB, raidID int64) error {
	rd, err := raid.NewRepo(db).Get(ctx, raidID)
	if err != nil {
		return err
	}
	if rd.ArchivedAt != nil || (rd.Status != validation.RaidStatusPlanned && rd.Status != validation.RaidStatusOpen) {
		return ErrRequestRaidState
	}
	return nil
}

// loadSeat returns the non-bench roster row of an active raid that is to be replaced.
func loadSeat(ctx context.Context, db bun.IDB, raidID, attendanceID int64) (*attendance.Attendance, error) {
	if err := requireActiveRaid(ctx, db, raidID); err != nil {
		return nil, err
	}
	seat, err := attendance.NewRepo(db).Get(ctx, attendanceID)
	if errors.Is(err, sql.ErrNoRows) || (err == nil && (seat.RaidID != raidID || seat.IsBench)) {
		return nil, ErrRequestConflict
	}
	if err != nil {
		return nil, err
	}
	hasLoot, err := hasUnwithdrawnLoot(ctx, db, seat)
	if err != nil {
		return nil, err
	}
	if hasLoot {
		return nil, ErrRequestHasLoot
	}
	return seat, nil
}

// loadRequestedSeat returns the seat of a request, or a conflict when somebody
// changed the seat since the request was made.
func loadRequestedSeat(ctx context.Context, db bun.IDB, req *Request) (*attendance.Attendance, error) {
	seat, err := loadSeat(ctx, db, req.RaidID, req.TargetAttendanceID)
	if err != nil {
		return nil, err
	}
	if seat.PlayerID != req.TargetPlayerID || seat.CharacterID != req.TargetCharacterID || seat.Role != req.CandidateRole {
		return nil, ErrRequestConflict
	}
	return seat, nil
}

// validateCandidate re-checks the candidate at the moment of a write; search results
// are advisory. hasLogin says whether the candidate must have a website login (an
// online request) or must not have one (a manual assignment).
func validateCandidate(ctx context.Context, db bun.IDB, seat *attendance.Attendance, playerID, characterID int64, spec string, hasLogin bool) (*character.Character, error) {
	if playerID == seat.PlayerID {
		return nil, ErrRequestInvalid
	}
	p, err := player.NewRepo(db).Get(ctx, playerID)
	if err != nil {
		return nil, invalidIfMissing(err)
	}
	if !p.Active || (p.Username != nil && strings.TrimSpace(*p.Username) != "") != hasLogin {
		return nil, ErrRequestInvalid
	}
	c, err := character.NewRepo(db).Get(ctx, characterID)
	if err != nil {
		return nil, invalidIfMissing(err)
	}
	if !c.Active || c.PlayerID != playerID {
		return nil, ErrRequestInvalid
	}
	if role, ok := RoleForSpec(c.Class, spec); !ok || role != seat.Role {
		return nil, ErrRequestInvalid
	}
	eligibleSpec, err := replacementCandidateHasSpec(ctx, db, seat.RaidID, playerID, characterID, spec, c)
	if err != nil {
		return nil, err
	}
	if !eligibleSpec {
		return nil, ErrRequestInvalid
	}
	rostered, err := replacementCandidateAlreadyRostered(ctx, db, seat.RaidID, seat.ID, playerID)
	if err != nil {
		return nil, err
	}
	if rostered > 0 {
		return nil, ErrRequestConflict
	}
	declined, err := replacementCandidateDeclined(ctx, db, seat.RaidID, playerID)
	if err != nil {
		return nil, err
	}
	if declined > 0 {
		return nil, ErrCandidateAbsent
	}
	return c, nil
}

func invalidIfMissing(err error) error {
	if errors.Is(err, sql.ErrNoRows) {
		return ErrRequestInvalid
	}
	return err
}

// hasUnwithdrawnLoot reports whether the character of a roster row still holds loot
// of the raid; such a row must keep its character (FR-13.8).
func hasUnwithdrawnLoot(ctx context.Context, db bun.IDB, row *attendance.Attendance) (bool, error) {
	awards, err := loot.NewRepo(db).ListByRaid(ctx, row.RaidID)
	if err != nil {
		return false, err
	}
	for _, award := range awards {
		if award.WithdrawnAt != nil {
			continue
		}
		if award.AwardedToCharacterID == nil && award.AwardedToPlayerID == row.PlayerID ||
			award.AwardedToCharacterID != nil && *award.AwardedToCharacterID == row.CharacterID {
			return true, nil
		}
	}
	return false, nil
}

// invite stores a new request for the seat. The roster stays unchanged until the
// candidate accepts.
func (s *RequestService) invite(ctx context.Context, tx bun.IDB, seat *attendance.Attendance, c *character.Character, spec string, actorID int64, action string) (*Request, error) {
	now := s.now()
	req := &Request{
		RaidID: seat.RaidID, TargetAttendanceID: seat.ID,
		TargetPlayerID: seat.PlayerID, TargetCharacterID: seat.CharacterID,
		CandidatePlayerID: c.PlayerID, CandidateCharacterID: c.ID,
		CandidateSpec: spec, CandidateRole: seat.Role,
		Status: RequestPending, RequestedAt: now, ExpiresAt: now.Add(RequestResponseWindow),
		CreatedByPlayerID: actorID, CreatedAt: now, UpdatedAt: now,
		TargetCharacterName: seat.CharacterName, CandidateCharacterName: c.Name,
	}
	if err := insertReplacementRequest(ctx, tx, req); err != nil {
		return nil, err
	}
	return req, requestAudit(ctx, tx, actorID, action, nil, req, "")
}

// Create invites one online candidate for a seat.
func (s *RequestService) Create(ctx context.Context, actorID, raidID, attendanceID, candidatePlayerID, candidateCharacterID int64, spec string) (*Request, error) {
	var created *Request
	err := s.transaction(ctx, func(ctx context.Context, tx bun.Tx) error {
		if err := s.requirePermission(ctx, tx, actorID, raidID); err != nil {
			return err
		}
		seat, err := loadSeat(ctx, tx, raidID, attendanceID)
		if err != nil {
			return err
		}
		c, err := validateCandidate(ctx, tx, seat, candidatePlayerID, candidateCharacterID, spec, true)
		if err != nil {
			return err
		}
		active, err := activeReplacementRequestForSeat(ctx, tx, seat.ID)
		if err != nil {
			return err
		}
		if active != nil {
			return ErrRequestConflict
		}
		created, err = s.invite(ctx, tx, seat, c, spec, actorID, "request_created")
		return err
	})
	if err != nil {
		return nil, err
	}
	return created, nil
}

// ListForRaid returns all requests of a raid, newest first. It shows an overdue
// request as waiting for staff without storing that; reads never write.
func (s *RequestService) ListForRaid(ctx context.Context, raidID int64) ([]Request, error) {
	rows, err := listReplacementRequestsForRaid(ctx, s.db, raidID)
	if err != nil {
		return nil, err
	}
	for i := range rows {
		if s.isOverdue(&rows[i]) {
			rows[i].Status = RequestLeadDecision
		}
	}
	return rows, nil
}

// ListMine returns the requests the player can still answer.
func (s *RequestService) ListMine(ctx context.Context, playerID int64) ([]Request, error) {
	return listMyReplacementRequests(ctx, s.db, playerID, s.now())
}

// assignSeat gives the seat to the candidate: it removes the candidate's bench rows
// and corrects the roster row, both through raidcorrection. The signup of the replaced
// player stays open (FR-12.8).
func assignSeat(ctx context.Context, tx bun.IDB, seat *attendance.Attendance, c *character.Character, spec string, actorID int64, reason string) (*attendance.Attendance, error) {
	correction := raidcorrection.NewService(raidcorrection.NewRepo(tx))
	bench, err := replacementBenchRows(ctx, tx, seat.RaidID, c.PlayerID)
	if err != nil {
		return nil, err
	}
	for _, row := range bench {
		err := correction.RemoveAttendanceForReplacement(ctx, seat.RaidID, row.ID, seat.ID, actorID, reason)
		if errors.Is(err, raidcorrection.ErrHasLoot) {
			return nil, ErrRequestHasLoot
		}
		if err != nil {
			return nil, err
		}
	}
	return correction.CorrectAttendance(ctx, seat.RaidID, seat.ID, actorID, reason,
		func(row *attendance.Attendance) {
			row.PlayerID, row.CharacterID = c.PlayerID, c.ID
			row.IsSubstitute = true
			row.LateJoin, row.EarlyLeave = false, false
			row.Notes = ""
		},
		raidcorrection.SnapshotPatch{CharacterName: &c.Name, Class: &c.Class, Spec: &spec},
	)
}

// Respond stores the answer of the invited player; an acceptance also moves the seat.
// Repeating the answer that closed the request returns it unchanged (FR-13.21).
func (s *RequestService) Respond(ctx context.Context, playerID, requestID int64, accept bool) (*Request, error) {
	var result *Request
	expired := false
	err := s.transaction(ctx, func(ctx context.Context, tx bun.Tx) error {
		req, err := loadReplacementRequest(ctx, tx, requestID)
		if err != nil {
			return err
		}
		if req.CandidatePlayerID != playerID {
			return ErrRequestForbidden
		}
		result = req
		if (accept && req.Status == RequestAssigned) || (!accept && req.Status == RequestDeclined) {
			return nil
		}
		if req.Status != RequestPending {
			return ErrRequestConflict
		}
		if s.isOverdue(req) {
			// The timeout must be stored, so the late answer is reported after the commit.
			expired = true
			return s.expire(ctx, tx, req)
		}
		now := s.now()
		if !accept {
			return changeStatus(ctx, tx, req, playerID, "candidate_declined", "", func(r *Request) {
				r.Status, r.RespondedAt, r.UpdatedAt = RequestDeclined, &now, now
			})
		}
		seat, err := loadRequestedSeat(ctx, tx, req)
		if err != nil {
			return err
		}
		c, err := validateCandidate(ctx, tx, seat, req.CandidatePlayerID, req.CandidateCharacterID, req.CandidateSpec, true)
		if err != nil {
			return err
		}
		if _, err := assignSeat(ctx, tx, seat, c, req.CandidateSpec, playerID, "Ersatzanfrage angenommen"); err != nil {
			return err
		}
		return changeStatus(ctx, tx, req, playerID, "candidate_accepted", "", func(r *Request) {
			r.Status, r.RespondedAt, r.UpdatedAt = RequestAssigned, &now, now
		})
	})
	if err != nil {
		return nil, err
	}
	if expired {
		return nil, ErrRequestExpired
	}
	return result, nil
}

// requirePermission checks the effective AddAttendance permission for this raid inside
// the write transaction. Being a raid leader grants nothing by itself (FR-10.17).
func (s *RequestService) requirePermission(ctx context.Context, db bun.IDB, actorID, raidID int64) error {
	p, err := player.NewRepo(db).Get(ctx, actorID)
	if err != nil || !p.Active {
		return ErrRequestForbidden
	}
	effective, err := raidpermission.EffectiveOn(ctx, db, actorID, raidID, p.Role)
	if err != nil {
		return err
	}
	if effective.Allowed&raidpermission.AddAttendance == 0 {
		return ErrRequestForbidden
	}
	return nil
}

// Decide closes a request whose response window is over: CANCEL ends it, NEXT invites
// another candidate for the same seat.
func (s *RequestService) Decide(ctx context.Context, actorID, raidID, requestID int64, action string, candidatePlayerID, candidateCharacterID int64, spec string) (*Request, error) {
	if action != "CANCEL" && action != "NEXT" {
		return nil, ErrRequestInvalid
	}
	var result *Request
	err := s.transaction(ctx, func(ctx context.Context, tx bun.Tx) error {
		if err := s.requirePermission(ctx, tx, actorID, raidID); err != nil {
			return err
		}
		req, err := loadReplacementRequest(ctx, tx, requestID)
		if err != nil {
			return err
		}
		if req.RaidID != raidID {
			return ErrRequestNotFound
		}
		if s.isOverdue(req) {
			if err := s.expire(ctx, tx, req); err != nil {
				return err
			}
		}
		if req.Status != RequestLeadDecision {
			return ErrRequestConflict
		}
		if action == "CANCEL" {
			result = req
			return s.closeByStaff(ctx, tx, req, RequestCancelled, actorID, "lead_cancelled", "Ersatzanfrage beendet")
		}
		seat, err := loadRequestedSeat(ctx, tx, req)
		if err != nil {
			return err
		}
		c, err := validateCandidate(ctx, tx, seat, candidatePlayerID, candidateCharacterID, spec, true)
		if err != nil {
			return err
		}
		if err := s.closeByStaff(ctx, tx, req, RequestSuperseded, actorID, "next_candidate_selected", "Nächster Kandidat angefragt"); err != nil {
			return err
		}
		result, err = s.invite(ctx, tx, seat, c, spec, actorID, "next_candidate_requested")
		return err
	})
	if err != nil {
		return nil, err
	}
	return result, nil
}

func (s *RequestService) closeByStaff(ctx context.Context, tx bun.IDB, req *Request, status RequestStatus, actorID int64, action, note string) error {
	return changeStatus(ctx, tx, req, actorID, action, note, func(r *Request) {
		r.Status, r.DecisionByPlayerID, r.DecisionNote, r.UpdatedAt = status, &actorID, note, s.now()
	})
}

// AssignManual puts a candidate without a website login on the seat. It cannot
// overtake a candidate who can still answer (FR-13.20).
func (s *RequestService) AssignManual(ctx context.Context, actorID, raidID, attendanceID, candidatePlayerID, candidateCharacterID int64, spec string) (*attendance.Attendance, error) {
	var assigned *attendance.Attendance
	err := s.transaction(ctx, func(ctx context.Context, tx bun.Tx) error {
		if err := s.requirePermission(ctx, tx, actorID, raidID); err != nil {
			return err
		}
		seat, err := loadSeat(ctx, tx, raidID, attendanceID)
		if err != nil {
			return err
		}
		c, err := validateCandidate(ctx, tx, seat, candidatePlayerID, candidateCharacterID, spec, false)
		if err != nil {
			return err
		}
		req, err := activeReplacementRequestForSeat(ctx, tx, seat.ID)
		if err != nil {
			return err
		}
		if req != nil {
			if s.isOverdue(req) {
				if err := s.expire(ctx, tx, req); err != nil {
					return err
				}
			}
			if req.Status != RequestLeadDecision {
				return ErrRequestConflict
			}
			if err := s.closeByStaff(ctx, tx, req, RequestCancelled, actorID, "lead_manual_assignment", "Platz manuell besetzt"); err != nil {
				return err
			}
		}
		assigned, err = assignSeat(ctx, tx, seat, c, spec, actorID, "Ersatz manuell übernommen")
		return err
	})
	if err != nil {
		return nil, err
	}
	return assigned, nil
}
