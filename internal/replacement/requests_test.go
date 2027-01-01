package replacement

import (
	"context"
	"encoding/json"
	"errors"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"raid-website/internal/attendance"
	"raid-website/internal/character"
	"raid-website/internal/db"
	"raid-website/internal/loot"
	"raid-website/internal/migrations"
	"raid-website/internal/player"
	"raid-website/internal/raid"
	"raid-website/internal/validation"
)

type requestFixture struct {
	database           *db.BunDB
	service            *RequestService
	raid               *raid.Raid
	leader             *player.Player
	target             *player.Player
	targetCharacter    *character.Character
	targetAttendanceID int64
	now                time.Time
}

func setupRequestFixture(t *testing.T) *requestFixture {
	t.Helper()
	ctx := context.Background()
	database, err := db.Open(ctx, "file:"+filepath.Join(t.TempDir(), "replacement.db")+"?_pragma=foreign_keys(1)")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_ = database.Close()
	})
	migrator, err := migrations.NewMigrator(database.DB)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := migrator.Migrate(ctx); err != nil {
		t.Fatal(err)
	}

	now := time.Date(2026, 12, 6, 18, 0, 0, 0, time.UTC)
	leader := &player.Player{
		Name: "Raidlead", Username: stringPointer("raidlead"),
		Role: validation.RoleRaidleader, Active: true,
		CreatedAt: now, UpdatedAt: now,
	}
	target := &player.Player{
		Name: "Target", Username: stringPointer("target"),
		Role: validation.RoleMember, Active: true,
		CreatedAt: now, UpdatedAt: now,
	}
	players := player.NewRepo(database.DB)
	for _, p := range []*player.Player{leader, target} {
		if err := players.Create(ctx, p); err != nil {
			t.Fatal(err)
		}
	}
	targetCharacter := &character.Character{
		PlayerID: target.ID, Name: "TargetHeal", Class: "Paladin",
		MainSpec: "Heilig", SecondSpec: "Schutz (Tank)", Active: true,
		CreatedAt: now, UpdatedAt: now,
	}
	if err := character.NewRepo(database.DB).Create(ctx, targetCharacter); err != nil {
		t.Fatal(err)
	}
	start := now.Add(time.Hour)
	raidRow := &raid.Raid{
		Name: "Test-Raid", RaidLeaderID: leader.ID,
		Status: validation.RaidStatusPlanned, ScheduledStart: &start,
		CreatedAt: now, UpdatedAt: now,
	}
	if err := raid.NewRepo(database.DB).Create(ctx, raidRow); err != nil {
		t.Fatal(err)
	}
	targetAttendance := &attendance.Attendance{
		RaidID: raidRow.ID, PlayerID: target.ID, CharacterID: targetCharacter.ID,
		CharacterName: targetCharacter.Name, Class: targetCharacter.Class,
		Spec: targetCharacter.MainSpec, Role: validation.RoleHeal,
		CreatedAt: now, UpdatedAt: now,
	}
	if err := attendance.NewRepo(database.DB).Create(ctx, targetAttendance); err != nil {
		t.Fatal(err)
	}

	return &requestFixture{
		database:           database,
		service:            NewRequestService(database.DB).WithClock(func() time.Time { return now }),
		raid:               raidRow,
		leader:             leader,
		target:             target,
		targetCharacter:    targetCharacter,
		targetAttendanceID: targetAttendance.ID,
		now:                now,
	}
}

func (f *requestFixture) addCandidate(t *testing.T, name string, bench bool) (*player.Player, *character.Character) {
	t.Helper()
	ctx := context.Background()
	p := &player.Player{
		Name: name, Username: stringPointer(name),
		Role: validation.RoleMember, Active: true,
		CreatedAt: f.now, UpdatedAt: f.now,
	}
	if err := player.NewRepo(f.database.DB).Create(ctx, p); err != nil {
		t.Fatal(err)
	}
	c := &character.Character{
		PlayerID: p.ID, Name: name + "Heal", Class: "Priester",
		MainSpec: "Heilig", SecondSpec: "Disziplin", Active: true,
		CreatedAt: f.now, UpdatedAt: f.now,
	}
	if err := character.NewRepo(f.database.DB).Create(ctx, c); err != nil {
		t.Fatal(err)
	}
	if bench {
		row := &attendance.Attendance{
			RaidID: f.raid.ID, PlayerID: p.ID, CharacterID: c.ID,
			CharacterName: c.Name, Class: c.Class, Spec: c.MainSpec,
			Role: validation.RoleHeal, IsBench: true,
			CreatedAt: f.now, UpdatedAt: f.now,
		}
		if err := attendance.NewRepo(f.database.DB).Create(ctx, row); err != nil {
			t.Fatal(err)
		}
	}
	return p, c
}

func stringPointer(value string) *string {
	return &value
}

func (f *requestFixture) addManualCandidate(t *testing.T, name string) (*player.Player, *character.Character) {
	t.Helper()
	ctx := context.Background()
	p := &player.Player{
		Name:      name,
		Role:      validation.RoleGuest,
		Active:    true,
		CreatedAt: f.now,
		UpdatedAt: f.now,
	}
	if err := player.NewRepo(f.database.DB).Create(ctx, p); err != nil {
		t.Fatal(err)
	}
	c := &character.Character{
		PlayerID:   p.ID,
		Name:       name + "Heal",
		Class:      "Priester",
		MainSpec:   "Heilig",
		SecondSpec: "",
		Active:     true,
		CreatedAt:  f.now,
		UpdatedAt:  f.now,
	}
	if err := character.NewRepo(f.database.DB).Create(ctx, c); err != nil {
		t.Fatal(err)
	}
	return p, c
}

func TestReplacementRequestAcceptanceMovesSeatAndRemovesBenchAtomically(t *testing.T) {
	f := setupRequestFixture(t)
	ctx := context.Background()
	candidate, candidateCharacter := f.addCandidate(t, "Candidate", true)

	_, err := f.database.DB.ExecContext(ctx,
		"INSERT INTO raid_signups (raid_id, player_id, character_id, spec, is_withdrawn, created_at, updated_at) VALUES (?, ?, ?, ?, FALSE, ?, ?)",
		f.raid.ID, f.target.ID, f.targetCharacter.ID, f.targetCharacter.MainSpec, f.now, f.now,
	)
	if err != nil {
		t.Fatal(err)
	}

	request, err := f.service.Create(ctx, f.leader.ID, f.raid.ID, f.targetAttendanceID, candidate.ID, candidateCharacter.ID, candidateCharacter.MainSpec)
	if err != nil {
		t.Fatal(err)
	}
	// Preserve the quick-add receipt when its bench row is consumed by replacement.
	rowsBefore, err := attendance.NewRepo(f.database.DB).ListByRaid(ctx, f.raid.ID)
	if err != nil {
		t.Fatal(err)
	}
	var candidateBenchID int64
	for _, row := range rowsBefore {
		if row.PlayerID == candidate.ID && row.IsBench {
			candidateBenchID = row.ID
		}
	}
	if candidateBenchID == 0 {
		t.Fatal("candidate bench row not found")
	}
	if _, err := f.database.DB.ExecContext(ctx,
		"INSERT INTO raid_quick_add_requests (raid_id, actor_id, request_id, payload, attendance_id) VALUES (?, ?, ?, ?, ?)",
		f.raid.ID, f.leader.ID, "replacement-quick-add", "{}", candidateBenchID,
	); err != nil {
		t.Fatal(err)
	}
	// Both list endpoints must scan their display-only joined columns into scan-only model fields.
	raidRequests, err := f.service.ListForRaid(ctx, f.raid.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(raidRequests) != 1 || raidRequests[0].TargetPlayerName != f.target.Name ||
		raidRequests[0].CandidatePlayerName != candidate.Name ||
		raidRequests[0].TargetCharacterName != f.targetCharacter.Name ||
		raidRequests[0].CandidateCharacterName != candidateCharacter.Name {
		t.Fatalf("raid replacement request display fields were not scanned: %+v", raidRequests)
	}
	myRequests, err := f.service.ListMine(ctx, candidate.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(myRequests) != 1 || myRequests[0].TargetPlayerName != f.target.Name ||
		myRequests[0].CandidatePlayerName != candidate.Name ||
		myRequests[0].RaidName != f.raid.Name {
		t.Fatalf("player replacement inbox display fields were not scanned: %+v", myRequests)
	}
	if request.Status != RequestPending || !request.ExpiresAt.Equal(f.now.Add(RequestResponseWindow)) {
		t.Fatalf("unexpected request state or expiry: %+v", request)
	}

	assigned, err := f.service.Respond(ctx, candidate.ID, request.ID, true)
	if err != nil {
		t.Fatal(err)
	}
	if assigned.Status != RequestAssigned {
		t.Fatalf("request status: got %s want %s", assigned.Status, RequestAssigned)
	}

	rows, err := attendance.NewRepo(f.database.DB).ListByRaid(ctx, f.raid.ID)
	if err != nil {
		t.Fatal(err)
	}
	var targetRow *attendance.Attendance
	var benchCount int
	for i := range rows {
		if rows[i].ID == request.TargetAttendanceID {
			targetRow = &rows[i]
		}
		if rows[i].IsBench {
			benchCount++
		}
	}
	if targetRow == nil || targetRow.PlayerID != candidate.ID || targetRow.CharacterID != candidateCharacter.ID {
		t.Fatalf("target seat was not transferred to the accepted character: %+v", targetRow)
	}
	if benchCount != 0 {
		t.Fatalf("candidate bench row remained after assignment: %d bench rows", benchCount)
	}
	var receiptAttendanceID int64
	if err := f.database.DB.QueryRowContext(ctx,
		"SELECT attendance_id FROM raid_quick_add_requests WHERE raid_id = ? AND actor_id = ? AND request_id = ?",
		f.raid.ID, f.leader.ID, "replacement-quick-add",
	).Scan(&receiptAttendanceID); err != nil {
		t.Fatal(err)
	}
	if receiptAttendanceID != targetRow.ID {
		t.Fatalf("quick-add receipt points at %d, want final seat %d", receiptAttendanceID, targetRow.ID)
	}

	var withdrawn bool
	if err := f.database.DB.QueryRowContext(ctx,
		"SELECT is_withdrawn FROM raid_signups WHERE raid_id = ? AND player_id = ? AND character_id = ?",
		f.raid.ID, f.target.ID, f.targetCharacter.ID,
	).Scan(&withdrawn); err != nil {
		t.Fatal(err)
	}
	if withdrawn {
		t.Fatal("the replaced player's signup must remain open after replacement")
	}

	stored, err := f.service.ListForRaid(ctx, f.raid.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(stored) != 1 || stored[0].Status != RequestAssigned {
		t.Fatalf("request history missing assigned state: %+v", stored)
	}
}

// FR-13.21: repeating the answer that already closed a request returns the stored
// request and changes nothing, while any other answer stays a conflict.
func TestReplacementRequestRepeatedAcceptIsIdempotent(t *testing.T) {
	f := setupRequestFixture(t)
	ctx := context.Background()
	candidate, candidateCharacter := f.addCandidate(t, "RepeatAccept", true)

	request, err := f.service.Create(ctx, f.leader.ID, f.raid.ID, f.targetAttendanceID, candidate.ID, candidateCharacter.ID, candidateCharacter.MainSpec)
	if err != nil {
		t.Fatal(err)
	}
	first, err := f.service.Respond(ctx, candidate.ID, request.ID, true)
	if err != nil {
		t.Fatal(err)
	}
	repeated, err := f.service.Respond(ctx, candidate.ID, request.ID, true)
	if err != nil {
		t.Fatalf("repeating the same acceptance must succeed: %v", err)
	}
	if repeated.ID != first.ID || repeated.Status != RequestAssigned {
		t.Fatalf("repeated acceptance changed the request: %+v", repeated)
	}
	if first.RespondedAt == nil || repeated.RespondedAt == nil || !repeated.RespondedAt.Equal(*first.RespondedAt) {
		t.Fatalf("repeated acceptance changed the response time: first %v, repeated %v", first.RespondedAt, repeated.RespondedAt)
	}

	// The opposite answer to a closed request is still a conflict.
	if _, err := f.service.Respond(ctx, candidate.ID, request.ID, false); !errors.Is(err, ErrRequestConflict) {
		t.Fatalf("declining an accepted request: got %v want ErrRequestConflict", err)
	}
	// Only the invited candidate may repeat the answer.
	if _, err := f.service.Respond(ctx, f.leader.ID, request.ID, true); !errors.Is(err, ErrRequestForbidden) {
		t.Fatalf("another player repeating the answer: got %v want ErrRequestForbidden", err)
	}
}

func TestReplacementRequestRepeatedDeclineIsIdempotent(t *testing.T) {
	f := setupRequestFixture(t)
	ctx := context.Background()
	candidate, candidateCharacter := f.addCandidate(t, "RepeatDecline", false)

	request, err := f.service.Create(ctx, f.leader.ID, f.raid.ID, f.targetAttendanceID, candidate.ID, candidateCharacter.ID, candidateCharacter.MainSpec)
	if err != nil {
		t.Fatal(err)
	}
	first, err := f.service.Respond(ctx, candidate.ID, request.ID, false)
	if err != nil {
		t.Fatal(err)
	}
	repeated, err := f.service.Respond(ctx, candidate.ID, request.ID, false)
	if err != nil {
		t.Fatalf("repeating the same decline must succeed: %v", err)
	}
	if repeated.ID != first.ID || repeated.Status != RequestDeclined {
		t.Fatalf("repeated decline changed the request: %+v", repeated)
	}

	// Accepting after a decline is still a conflict and must not move the seat.
	if _, err := f.service.Respond(ctx, candidate.ID, request.ID, true); !errors.Is(err, ErrRequestConflict) {
		t.Fatalf("accepting a declined request: got %v want ErrRequestConflict", err)
	}
	seat, err := attendance.NewRepo(f.database.DB).Get(ctx, f.targetAttendanceID)
	if err != nil {
		t.Fatal(err)
	}
	if seat.PlayerID != f.target.ID || seat.CharacterID != f.targetCharacter.ID {
		t.Fatalf("a rejected answer moved the seat: %+v", seat)
	}
}

func TestReplacementRequestHistoryDoesNotRestrictDeletingTargetAttendance(t *testing.T) {
	f := setupRequestFixture(t)
	ctx := context.Background()
	candidate, candidateCharacter := f.addCandidate(t, "HistoryCandidate", false)

	request, err := f.service.Create(ctx, f.leader.ID, f.raid.ID, f.targetAttendanceID, candidate.ID, candidateCharacter.ID, candidateCharacter.MainSpec)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.service.Respond(ctx, candidate.ID, request.ID, false); err != nil {
		t.Fatal(err)
	}

	// A declined request is history only; removing the roster row must remain possible.
	if _, err := f.database.DB.ExecContext(ctx, "DELETE FROM raid_attendance WHERE id = ?", f.targetAttendanceID); err != nil {
		t.Fatalf("deleting an attendance row referenced only by request history should succeed: %v", err)
	}
	history, err := f.service.ListForRaid(ctx, f.raid.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(history) != 1 || history[0].ID != request.ID ||
		history[0].TargetAttendanceID != f.targetAttendanceID || history[0].Status != RequestDeclined {
		t.Fatalf("replacement request history was not retained after attendance deletion: %+v", history)
	}
}

func TestReplacementRequestTimeoutRequiresStaffDecision(t *testing.T) {
	f := setupRequestFixture(t)
	ctx := context.Background()
	first, firstCharacter := f.addCandidate(t, "First", false)
	second, secondCharacter := f.addCandidate(t, "Second", false)

	request, err := f.service.Create(ctx, f.leader.ID, f.raid.ID, f.targetAttendanceID, first.ID, firstCharacter.ID, firstCharacter.MainSpec)
	if err != nil {
		t.Fatal(err)
	}

	expiredService := f.service.WithClock(func() time.Time { return f.now.Add(16 * time.Minute) })
	if _, err := expiredService.Respond(ctx, first.ID, request.ID, true); !errors.Is(err, ErrRequestExpired) {
		t.Fatalf("late response error: got %v want ErrRequestExpired", err)
	}
	rows, err := expiredService.ListForRaid(ctx, f.raid.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 1 || rows[0].Status != RequestLeadDecision {
		t.Fatalf("expired request was not escalated: %+v", rows)
	}

	if _, err := expiredService.Decide(ctx, first.ID, f.raid.ID, request.ID, "CANCEL", 0, 0, ""); !errors.Is(err, ErrRequestForbidden) {
		t.Fatalf("candidate must not decide for staff: %v", err)
	}
	next, err := expiredService.Decide(ctx, f.leader.ID, f.raid.ID, request.ID, "NEXT", second.ID, secondCharacter.ID, secondCharacter.MainSpec)
	if err != nil {
		t.Fatal(err)
	}
	if next.Status != RequestPending || !next.ExpiresAt.Equal(f.now.Add(31*time.Minute)) {
		t.Fatalf("next request did not receive a new response window: %+v", next)
	}

	cancelService := f.service.WithClock(func() time.Time { return f.now.Add(32 * time.Minute) })
	if _, err := cancelService.Decide(ctx, f.leader.ID, f.raid.ID, next.ID, "CANCEL", 0, 0, ""); err != nil {
		t.Fatal(err)
	}
	rows, err = cancelService.ListForRaid(ctx, f.raid.ID)
	if err != nil {
		t.Fatal(err)
	}
	statusByID := make(map[int64]RequestStatus)
	for _, row := range rows {
		statusByID[row.ID] = row.Status
	}
	if statusByID[request.ID] != RequestSuperseded || statusByID[next.ID] != RequestCancelled {
		t.Fatalf("unexpected request history after next/cancel: %+v", statusByID)
	}
}

func TestManualAssignmentWaitsForRequestExpiry(t *testing.T) {
	f := setupRequestFixture(t)
	ctx := context.Background()
	requestCandidate, requestCharacter := f.addCandidate(t, "OnlineCandidate", false)
	manualCandidate, manualCharacter := f.addManualCandidate(t, "GuestNoLogin")
	// Manual candidates can also be selected from the bench; that row must be
	// removed before CorrectAttendance performs its duplicate-roster check.
	manualBench := &attendance.Attendance{
		RaidID: f.raid.ID, PlayerID: manualCandidate.ID, CharacterID: manualCharacter.ID,
		CharacterName: manualCharacter.Name, Class: manualCharacter.Class, Spec: manualCharacter.MainSpec,
		Role: validation.RoleHeal, IsBench: true, CreatedAt: f.now, UpdatedAt: f.now,
	}
	if err := attendance.NewRepo(f.database.DB).Create(ctx, manualBench); err != nil {
		t.Fatal(err)
	}

	request, err := f.service.Create(
		ctx, f.leader.ID, f.raid.ID, f.targetAttendanceID,
		requestCandidate.ID, requestCharacter.ID, requestCharacter.MainSpec,
	)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.service.AssignManual(
		ctx, f.leader.ID, f.raid.ID, f.targetAttendanceID,
		manualCandidate.ID, manualCharacter.ID, manualCharacter.MainSpec,
	); !errors.Is(err, ErrRequestConflict) {
		t.Fatalf("manual assignment must not bypass a live response window: %v", err)
	}

	expiredService := f.service.WithClock(func() time.Time { return f.now.Add(16 * time.Minute) })
	if _, err := expiredService.AssignManual(
		ctx, f.leader.ID, f.raid.ID, f.targetAttendanceID,
		manualCandidate.ID, manualCharacter.ID, manualCharacter.MainSpec,
	); err != nil {
		t.Fatal(err)
	}
	stored, err := expiredService.ListForRaid(ctx, f.raid.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(stored) != 1 || stored[0].ID != request.ID || stored[0].Status != RequestCancelled {
		t.Fatalf("expired request was not closed by manual takeover: %+v", stored)
	}
	rows, err := attendance.NewRepo(f.database.DB).ListByRaid(ctx, f.raid.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 1 || rows[0].PlayerID != manualCandidate.ID || rows[0].CharacterID != manualCharacter.ID {
		t.Fatalf("manual candidate did not receive the selected seat: %+v", rows)
	}
}

func TestReplacementRejectsCandidateBenchRemovalWhenBenchCharacterHasUnwithdrawnLoot(t *testing.T) {
	f := setupRequestFixture(t)
	ctx := context.Background()
	candidate, benchCharacter := f.addCandidate(t, "BenchWithLoot", true)
	otherCharacter := &character.Character{
		PlayerID: candidate.ID, Name: "OtherHeal", Class: "Priester",
		MainSpec: "Heilig", SecondSpec: "Disziplin", Active: true,
		CreatedAt: f.now, UpdatedAt: f.now,
	}
	if err := character.NewRepo(f.database.DB).Create(ctx, otherCharacter); err != nil {
		t.Fatal(err)
	}
	lootAward := &loot.Award{
		RaidID: f.raid.ID, Boss: "Boss", ItemID: "123", ItemName: "Loot",
		AwardedToPlayerID: candidate.ID, AwardedToCharacterID: &benchCharacter.ID,
		AwardedToCharacterName: benchCharacter.Name, AwardedByPlayerID: f.leader.ID,
		Source: "manual", AwardMethod: loot.Main, AwardedAt: f.now,
		CreatedAt: f.now, UpdatedAt: f.now,
	}
	if err := loot.NewRepo(f.database.DB).CreateAward(ctx, lootAward); err != nil {
		t.Fatal(err)
	}
	request, err := f.service.Create(ctx, f.leader.ID, f.raid.ID, f.targetAttendanceID, candidate.ID, otherCharacter.ID, otherCharacter.MainSpec)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.service.Respond(ctx, candidate.ID, request.ID, true); !errors.Is(err, ErrRequestHasLoot) {
		t.Fatalf("candidate bench loot should block the replacement: %v", err)
	}
	target, err := attendance.NewRepo(f.database.DB).Get(ctx, f.targetAttendanceID)
	if err != nil {
		t.Fatal(err)
	}
	if target.PlayerID != f.target.ID || target.CharacterID != f.targetCharacter.ID {
		t.Fatalf("target seat changed despite bench loot: %+v", target)
	}
	rows, err := attendance.NewRepo(f.database.DB).ListByRaid(ctx, f.raid.ID)
	if err != nil {
		t.Fatal(err)
	}
	benchStillThere := false
	for _, row := range rows {
		if row.PlayerID == candidate.ID && row.IsBench && row.CharacterID == benchCharacter.ID {
			benchStillThere = true
		}
	}
	if !benchStillThere {
		t.Fatal("bench row holding unwithdrawn loot was removed")
	}
	stored, err := loadReplacementRequest(ctx, f.database.DB, request.ID)
	if err != nil {
		t.Fatal(err)
	}
	if stored.Status != RequestPending {
		t.Fatalf("request should remain pending after rolled-back transfer, got %s", stored.Status)
	}
}

func TestReplacementListReadsDoNotPersistExpiryAndHideExpiredInboxEntries(t *testing.T) {
	f := setupRequestFixture(t)
	ctx := context.Background()
	candidate, candidateCharacter := f.addCandidate(t, "ReadOnlyExpiry", false)
	request, err := f.service.Create(ctx, f.leader.ID, f.raid.ID, f.targetAttendanceID, candidate.ID, candidateCharacter.ID, candidateCharacter.MainSpec)
	if err != nil {
		t.Fatal(err)
	}
	expired := f.service.WithClock(func() time.Time { return f.now.Add(16 * time.Minute) })
	staffRows, err := expired.ListForRaid(ctx, f.raid.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(staffRows) != 1 || staffRows[0].Status != RequestLeadDecision {
		t.Fatalf("staff read should project expired state: %+v", staffRows)
	}
	inbox, err := expired.ListMine(ctx, candidate.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(inbox) != 0 {
		t.Fatalf("expired request appeared in player inbox: %+v", inbox)
	}
	stored, err := loadReplacementRequest(ctx, f.database.DB, request.ID)
	if err != nil {
		t.Fatal(err)
	}
	if stored.Status != RequestPending {
		t.Fatalf("read endpoint persisted expiry status %s", stored.Status)
	}
}

// FR-26.1, FR-30.4: an accepted request writes one roster entry and one entry per
// status change, and no snapshot names a player.
func TestReplacementAuditHasNoDuplicatesAndNoPlayerNames(t *testing.T) {
	f := setupRequestFixture(t)
	ctx := context.Background()
	candidate, c := f.addCandidate(t, "Kandidatin", false)
	request, err := f.service.Create(ctx, f.leader.ID, f.raid.ID, f.targetAttendanceID, candidate.ID, c.ID, c.MainSpec)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.service.Respond(ctx, candidate.ID, request.ID, true); err != nil {
		t.Fatal(err)
	}
	rows, err := f.database.DB.QueryContext(ctx, "SELECT entity_type, action, COALESCE(before_json, ''), COALESCE(after_json, '') FROM audit_log ORDER BY id")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = rows.Close() }()
	var actions []string
	for rows.Next() {
		var entity, action, before, after string
		if err := rows.Scan(&entity, &action, &before, &after); err != nil {
			t.Fatal(err)
		}
		actions = append(actions, entity+"/"+action)
		if entity != "replacement_request" {
			continue
		}
		for _, snapshot := range []string{before, after} {
			if snapshot == "" || snapshot == "null" {
				continue
			}
			var view map[string]any
			if err := json.Unmarshal([]byte(snapshot), &view); err != nil {
				t.Fatal(err)
			}
			for _, key := range []string{"target_player_name", "candidate_player_name"} {
				if name, _ := view[key].(string); name != "" {
					t.Errorf("%s snapshot names a player: %s", action, snapshot)
				}
			}
			if view["candidate_character_name"] != c.Name {
				t.Errorf("%s snapshot has no character name: %s", action, snapshot)
			}
		}
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	want := "replacement_request/request_created attendance/correction replacement_request/candidate_accepted"
	if got := strings.Join(actions, " "); got != want {
		t.Fatalf("audit entries: got %q want %q", got, want)
	}
}

// FR-13.17: a ranged player can be asked for a melee seat and the seat moves.
func TestOtherDamageGroupCanBeRequested(t *testing.T) {
	f := setupRequestFixture(t)
	ctx := context.Background()
	if _, err := f.database.DB.ExecContext(ctx, "UPDATE raid_attendance SET class = 'Krieger', spec = 'Furor', role = 'DD' WHERE id = ?", f.targetAttendanceID); err != nil {
		t.Fatal(err)
	}
	candidate, c := f.addCandidate(t, "Magierin", false)
	if _, err := f.database.DB.ExecContext(ctx, "UPDATE characters SET class = 'Magier', main_spec = 'Feuer', second_spec = '' WHERE id = ?", c.ID); err != nil {
		t.Fatal(err)
	}
	request, err := f.service.Create(ctx, f.leader.ID, f.raid.ID, f.targetAttendanceID, candidate.ID, c.ID, "Feuer")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.service.Respond(ctx, candidate.ID, request.ID, true); err != nil {
		t.Fatal(err)
	}
	seat, err := attendance.NewRepo(f.database.DB).Get(ctx, f.targetAttendanceID)
	if err != nil {
		t.Fatal(err)
	}
	if seat.CharacterID != c.ID || seat.Spec != "Feuer" || seat.Role != validation.RoleDD || !seat.IsSubstitute {
		t.Fatalf("seat was not given to the ranged player: %+v", seat)
	}
}

// FR-13.16, FR-13.17: the search uses raid history and gear score, and searches the
// directory only for a query.
func TestSearchCandidatesUsesHistoryGearScoreAndDirectory(t *testing.T) {
	f := setupRequestFixture(t)
	ctx := context.Background()
	regular, regularCharacter := f.addCandidate(t, "Stammspieler", true)
	_, rareCharacter := f.addCandidate(t, "Selten", true)
	_, directoryCharacter := f.addCandidate(t, "Verzeichnis", false)
	for id, score := range map[int64]int{regularCharacter.ID: 5900, rareCharacter.ID: 5500, directoryCharacter.ID: 5800} {
		if _, err := f.database.DB.ExecContext(ctx, "UPDATE characters SET gear_score = ? WHERE id = ?", score, id); err != nil {
			t.Fatal(err)
		}
	}
	completed := f.now.Add(-7 * 24 * time.Hour)
	past := &raid.Raid{Name: "Letzte Woche", RaidLeaderID: f.leader.ID, Status: validation.RaidStatusCompleted, ScheduledStart: &completed, CompletedAt: &completed, CreatedAt: completed, UpdatedAt: completed}
	if err := raid.NewRepo(f.database.DB).Create(ctx, past); err != nil {
		t.Fatal(err)
	}
	if err := attendance.NewRepo(f.database.DB).Create(ctx, &attendance.Attendance{
		RaidID: past.ID, PlayerID: regular.ID, CharacterID: regularCharacter.ID, CharacterName: regularCharacter.Name,
		Class: regularCharacter.Class, Spec: regularCharacter.MainSpec, Role: validation.RoleHeal, CreatedAt: completed, UpdatedAt: completed,
	}); err != nil {
		t.Fatal(err)
	}
	roster, err := attendance.NewRepo(f.database.DB).ListByRaid(ctx, f.raid.ID)
	if err != nil {
		t.Fatal(err)
	}
	search := func(minimum *int, query string) []Candidate {
		t.Helper()
		got, err := f.service.SearchCandidates(ctx, f.raid, Input{
			Attendance: roster,
			Vacancy:    Vacancy{Role: validation.RoleHeal, MinGearScore: minimum, ExcludedPlayerID: f.target.ID},
		}, f.targetAttendanceID, query)
		if err != nil {
			t.Fatal(err)
		}
		return got
	}

	got := search(nil, "")
	if len(got) != 2 || got[0].CharacterID != rareCharacter.ID || got[1].CharacterID != regularCharacter.ID {
		t.Fatalf("the player with fewer recent raids should come first: %+v", got)
	}
	if got[1].RecentAttendanceCount != 1 || got[1].LastPlayedAt == nil || !got[1].LastPlayedAt.Equal(completed) {
		t.Fatalf("raid history missing: %+v", got[1])
	}
	minimum := 5800
	if got := search(&minimum, ""); len(got) != 1 || got[0].CharacterID != regularCharacter.ID {
		t.Fatalf("minimum gear score was not applied: %+v", got)
	}
	found := false
	for _, c := range search(nil, "verzeich") {
		found = found || (c.CharacterID == directoryCharacter.ID && c.Source == "DIRECTORY")
	}
	if !found {
		t.Fatal("directory search did not find the character")
	}
	if _, err := f.service.SearchCandidates(ctx, f.raid, Input{}, f.targetAttendanceID, "v"); !errors.Is(err, ErrRequestInvalid) {
		t.Fatalf("one-letter directory query: got %v want ErrRequestInvalid", err)
	}
}
