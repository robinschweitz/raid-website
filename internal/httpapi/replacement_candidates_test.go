package httpapi_test

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"testing"
	"time"

	"raid-website/internal/attendance"
	"raid-website/internal/character"
	"raid-website/internal/raid"
	"raid-website/internal/raidpermission"
	"raid-website/internal/raidsignup"
	"raid-website/internal/replacement"
	"raid-website/internal/validation"
)

func TestReplacementCandidateSearchIsReadOnlyAndRaidScoped(t *testing.T) {
	srv, database := setupServer(t)
	client := srv.Client()
	ctx := context.Background()

	admin := seedAccount(t, database, "replacement-permission-admin", "pw", validation.RoleAdmin)
	staff := seedAccount(t, database, "replacement-staff", "pw", validation.RoleRaidassistent)
	benchPlayer := seedAccount(t, database, "replacement-bench", "pw", validation.RoleMember)
	signupPlayer := seedAccount(t, database, "replacement-signup", "pw", validation.RoleMember)
	declinedPlayer := seedAccount(t, database, "replacement-declined", "pw", validation.RoleMember)

	staffToken := login(t, client, srv, "replacement-staff", "pw")
	memberToken := login(t, client, srv, "replacement-signup", "pw")

	now := time.Now().UTC()
	start := now.Add(time.Hour)
	rd := &raid.Raid{Name: "Replacement", RaidLeaderID: staff, Status: validation.RaidStatusPlanned, ScheduledStart: &start, CreatedAt: now, UpdatedAt: now}
	if err := raid.NewRepo(database).Create(ctx, rd); err != nil {
		t.Fatal(err)
	}
	if err := (raidpermission.Repo{DB: database}).SetPolicy(ctx, admin, staff, raidpermission.Policy{Allowed: raidpermission.AddAttendance, AssignedOnly: true}); err != nil {
		t.Fatal(err)
	}

	createCharacter := func(owner int64, name, className, mainSpec, secondSpec string, gearScore int) *character.Character {
		t.Helper()
		c := &character.Character{
			PlayerID: owner, Name: name, Class: className, MainSpec: mainSpec,
			SecondSpec: secondSpec, GearScore: &gearScore, Active: true,
			CreatedAt: now, UpdatedAt: now,
		}
		if err := character.NewRepo(database).Create(ctx, c); err != nil {
			t.Fatal(err)
		}
		return c
	}

	benchChar := createCharacter(benchPlayer, "BaumHeil", "Druide", "Wiederherstellung (Baum)", "Gleichgewicht (Eule)", 5500)
	signupChar := createCharacter(signupPlayer, "Diszi", "Priester", "Disziplin", "Heilig", 5600)
	declinedChar := createCharacter(declinedPlayer, "Holy", "Priester", "Heilig", "Disziplin", 5700)

	if err := attendance.NewRepo(database).Create(ctx, &attendance.Attendance{
		RaidID: rd.ID, PlayerID: benchPlayer, CharacterID: benchChar.ID,
		CharacterName: benchChar.Name, Class: benchChar.Class, Spec: benchChar.MainSpec,
		Role: validation.RoleHeal, IsBench: true, CreatedAt: now, UpdatedAt: now,
	}); err != nil {
		t.Fatal(err)
	}

	seatOwner := seedAccount(t, database, "replacement-seat", "pw", validation.RoleMember)
	seatChar := createCharacter(seatOwner, "Platzhalter", "Priester", "Disziplin", "Heilig", 5600)
	seat := &attendance.Attendance{
		RaidID: rd.ID, PlayerID: seatOwner, CharacterID: seatChar.ID,
		CharacterName: seatChar.Name, Class: seatChar.Class, Spec: seatChar.MainSpec,
		Role: validation.RoleHeal, CreatedAt: now, UpdatedAt: now,
	}
	if err := attendance.NewRepo(database).Create(ctx, seat); err != nil {
		t.Fatal(err)
	}

	signups := raidsignup.NewService(raidsignup.NewRepo(database))
	if err := signups.SetEnabled(ctx, rd.ID, staff, true); err != nil {
		t.Fatal(err)
	}
	if err := signups.Save(ctx, rd.ID, signupPlayer, []raidsignup.Choice{{CharacterID: signupChar.ID, Specs: []string{"Disziplin"}}}); err != nil {
		t.Fatal(err)
	}
	if err := signups.Save(ctx, rd.ID, declinedPlayer, []raidsignup.Choice{{CharacterID: declinedChar.ID, Specs: []string{"Heilig"}}}); err != nil {
		t.Fatal(err)
	}
	if err := signups.Decline(ctx, rd.ID, declinedPlayer, declinedPlayer, "Kann nicht kommen", raidsignup.AbsenceDeclined); err != nil {
		t.Fatal(err)
	}

	beforeAttendance, err := attendance.NewRepo(database).ListByRaid(ctx, rd.ID)
	if err != nil {
		t.Fatal(err)
	}
	beforeSignups, err := signups.Overview(ctx, rd.ID)
	if err != nil {
		t.Fatal(err)
	}

	url := fmt.Sprintf("%s/api/v1/raids/%d/attendance/replacement-candidates?role=HEAL&class=Priester&spec=Disziplin&min_gear_score=5400&target_attendance_id=%d", srv.URL, rd.ID, seat.ID)
	status, body := do(t, client, http.MethodGet, url, staffToken, nil)
	if status != http.StatusOK {
		t.Fatalf("staff candidate search: %d %s", status, body)
	}
	var response struct {
		Data []replacement.Candidate `json:"data"`
	}
	if err := json.Unmarshal(body, &response); err != nil {
		t.Fatal(err)
	}
	if len(response.Data) != 2 {
		t.Fatalf("got %d candidates, want 2: %s", len(response.Data), body)
	}
	if response.Data[0].CharacterID != signupChar.ID || response.Data[0].Stage != 1 {
		t.Fatalf("exact signup candidate should rank first: %+v", response.Data[0])
	}
	if response.Data[1].CharacterID != benchChar.ID || response.Data[1].Source != "BENCH" || response.Data[1].Stage != 3 {
		t.Fatalf("role-compatible bench alternative missing: %+v", response.Data[1])
	}
	for _, candidate := range response.Data {
		if candidate.CharacterID == declinedChar.ID {
			t.Fatal("declined player was included in the replacement recommendations")
		}
	}

	afterAttendance, err := attendance.NewRepo(database).ListByRaid(ctx, rd.ID)
	if err != nil {
		t.Fatal(err)
	}
	afterSignups, err := signups.Overview(ctx, rd.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(afterAttendance) != len(beforeAttendance) || len(afterSignups.Entries) != len(beforeSignups.Entries) {
		t.Fatal("read-only search changed attendance or signups")
	}

	status, _ = do(t, client, http.MethodGet, url, "", nil)
	if status != http.StatusUnauthorized {
		t.Fatalf("anonymous candidate search: %d, want 401", status)
	}
	status, _ = do(t, client, http.MethodGet, url, memberToken, nil)
	if status != http.StatusForbidden {
		t.Fatalf("member candidate search: %d, want 403", status)
	}

	// The old Roster bit now grants only absence-note entry; it must not grant
	// access to replacement search or any other roster-add operation.
	legacyStaff := seedAccount(t, database, "replacement-legacy-roster", "pw", validation.RoleRaidassistent)
	legacyRaid := &raid.Raid{Name: "Legacy bit", RaidLeaderID: legacyStaff, Status: validation.RaidStatusPlanned, ScheduledStart: &start, CreatedAt: now, UpdatedAt: now}
	if err := raid.NewRepo(database).Create(ctx, legacyRaid); err != nil {
		t.Fatal(err)
	}
	if err := (raidpermission.Repo{DB: database}).SetPolicy(ctx, admin, legacyStaff, raidpermission.Policy{Allowed: raidpermission.Roster, AssignedOnly: true}); err != nil {
		t.Fatal(err)
	}
	legacyToken := login(t, client, srv, "replacement-legacy-roster", "pw")
	legacyURL := fmt.Sprintf("%s/api/v1/raids/%d/attendance/replacement-candidates?role=HEAL", srv.URL, legacyRaid.ID)
	status, body = do(t, client, http.MethodGet, legacyURL, legacyToken, nil)
	if status != http.StatusForbidden {
		t.Fatalf("legacy Roster bit must not grant replacement search: %d %s, want 403", status, body)
	}

	otherRaid := &raid.Raid{Name: "Other occurrence", RaidLeaderID: signupPlayer, Status: validation.RaidStatusPlanned, ScheduledStart: &start, CreatedAt: now, UpdatedAt: now}
	if err := raid.NewRepo(database).Create(ctx, otherRaid); err != nil {
		t.Fatal(err)
	}
	otherURL := fmt.Sprintf("%s/api/v1/raids/%d/attendance/replacement-candidates?role=HEAL", srv.URL, otherRaid.ID)
	status, body = do(t, client, http.MethodGet, otherURL, staffToken, nil)
	if status != http.StatusForbidden {
		t.Fatalf("assistant without this raid's AddAttendance permission: %d %s, want 403", status, body)
	}
}

func TestReplacementCandidateSearchRejectsInvalidVacancyAndFinishedRaid(t *testing.T) {
	srv, database := setupServer(t)
	client := srv.Client()
	ctx := context.Background()
	staff := seedAccount(t, database, "replacement-validation-staff", "pw", validation.RoleRaidassistent)
	token := login(t, client, srv, "replacement-validation-staff", "pw")
	now := time.Now().UTC()
	start := now.Add(time.Hour)
	rd := &raid.Raid{Name: "Finished", RaidLeaderID: staff, Status: validation.RaidStatusCompleted, ScheduledStart: &start, CreatedAt: now, UpdatedAt: now}
	if err := raid.NewRepo(database).Create(ctx, rd); err != nil {
		t.Fatal(err)
	}

	base := fmt.Sprintf("%s/api/v1/raids/%d/attendance/replacement-candidates", srv.URL, rd.ID)
	status, _ := do(t, client, http.MethodGet, base+"?role=INVALID", token, nil)
	if status != http.StatusBadRequest {
		t.Fatalf("invalid role: %d, want 400", status)
	}
	status, _ = do(t, client, http.MethodGet, base+"?role=HEAL&class=Priester&spec=Frost", token, nil)
	if status != http.StatusBadRequest {
		t.Fatalf("invalid class/spec combination: %d, want 400", status)
	}
	status, _ = do(t, client, http.MethodGet, base+"?role=HEAL", token, nil)
	if status != http.StatusBadRequest {
		t.Fatalf("missing target seat: %d, want 400", status)
	}
	status, _ = do(t, client, http.MethodGet, base+"?role=HEAL&target_attendance_id=1", token, nil)
	if status != http.StatusConflict {
		t.Fatalf("finished raid: %d, want 409", status)
	}
}

// replacementSeat adds a healer seat for the fixture's other player and a second
// healer owned by the subscribed member.
func (f *pushFixture) replacementSeat() (seatID, candidateChar int64) {
	f.t.Helper()
	ctx := context.Background()
	now := time.Now().UTC()
	target := &character.Character{PlayerID: f.other, Name: "Platzheilung", Class: "Priester", MainSpec: "Heilig", Active: true, CreatedAt: now, UpdatedAt: now}
	candidate := &character.Character{PlayerID: f.member, Name: "Ersatzheilung", Class: "Priester", MainSpec: "Heilig", Active: true, CreatedAt: now, UpdatedAt: now}
	for _, c := range []*character.Character{target, candidate} {
		if err := character.NewRepo(f.db).Create(ctx, c); err != nil {
			f.t.Fatal(err)
		}
	}
	seat := &attendance.Attendance{RaidID: f.raidID, PlayerID: f.other, CharacterID: target.ID, CharacterName: target.Name, Class: target.Class, Spec: target.MainSpec, Role: validation.RoleHeal, CreatedAt: now, UpdatedAt: now}
	if err := attendance.NewRepo(f.db).Create(ctx, seat); err != nil {
		f.t.Fatal(err)
	}
	return seat.ID, candidate.ID
}

func (f *pushFixture) requestReplacement(token string, seatID, playerID, characterID int64) (int, []byte) {
	return do(f.t, f.srv.Client(), http.MethodPost, fmt.Sprintf("%s/api/v1/raids/%d/attendance/replacement-requests", f.srv.URL, f.raidID), token,
		map[string]any{"target_attendance_id": seatID, "candidate_player_id": playerID, "candidate_character_id": characterID, "spec": "Heilig"})
}

// FR-32.2: only the invited player gets the message, for the first request and for the
// next candidate after a timeout, and a rejected request sends nothing.
func TestReplacementRequestNotifiesOnlyTheCandidate(t *testing.T) {
	f := newPushFixture(t)
	f.subscribe(f.memberToken, endpointFor("member"), http.StatusCreated)
	f.subscribe(f.otherToken, endpointFor("other"), http.StatusCreated)
	seatID, candidateChar := f.replacementSeat()

	expectCandidateOnly := func(step string) {
		t.Helper()
		sent := f.sender.take()
		if len(sent) != 1 || sent[0].endpoint != endpointFor("member") || sent[0].payload != `{"kind":"replacement"}` {
			t.Fatalf("%s sent = %+v", step, sent)
		}
	}
	status, raw := f.requestReplacement(f.staffToken, seatID, f.member, candidateChar)
	if status != http.StatusCreated {
		t.Fatalf("create request: %d %s", status, raw)
	}
	expectCandidateOnly("first request")
	if status, raw := f.requestReplacement(f.staffToken, seatID, f.member, candidateChar); status != http.StatusConflict {
		t.Fatalf("second request for the seat: %d %s, want 409", status, raw)
	}
	if sent := f.sender.take(); len(sent) != 0 {
		t.Fatalf("rejected request sent %+v", sent)
	}

	if _, err := f.db.ExecContext(context.Background(), "UPDATE replacement_requests SET expires_at = ?", time.Now().UTC().Add(-time.Minute)); err != nil {
		t.Fatal(err)
	}
	var created struct {
		Data replacement.Request `json:"data"`
	}
	if err := json.Unmarshal(raw, &created); err != nil {
		t.Fatal(err)
	}
	decisionURL := fmt.Sprintf("%s/api/v1/raids/%d/attendance/replacement-requests/%d/decision", f.srv.URL, f.raidID, created.Data.ID)
	status, raw = do(t, f.srv.Client(), http.MethodPost, decisionURL, f.staffToken, map[string]any{"action": "NEXT", "candidate_player_id": f.member, "candidate_character_id": candidateChar, "spec": "Heilig"})
	if status != http.StatusOK {
		t.Fatalf("next candidate: %d %s", status, raw)
	}
	expectCandidateOnly("next request")
}

// A guest with a login can be asked and can accept, but gets no push message (FR-32.1).
func TestReplacementRequestToGuestSendsNoPush(t *testing.T) {
	f := newPushFixture(t)
	f.subscribe(f.memberToken, endpointFor("member"), http.StatusCreated)
	seatID, candidateChar := f.replacementSeat()
	if _, err := f.db.ExecContext(context.Background(), "UPDATE players SET role = 'GUEST' WHERE id = ?", f.member); err != nil {
		t.Fatal(err)
	}
	status, raw := f.requestReplacement(f.staffToken, seatID, f.member, candidateChar)
	if status != http.StatusCreated {
		t.Fatalf("request to guest: %d %s", status, raw)
	}
	if sent := f.sender.take(); len(sent) != 0 {
		t.Fatalf("guest got a push message: %+v", sent)
	}
	var created struct {
		Data replacement.Request `json:"data"`
	}
	if err := json.Unmarshal(raw, &created); err != nil {
		t.Fatal(err)
	}
	respond := fmt.Sprintf("%s/api/v1/replacement-requests/%d/respond", f.srv.URL, created.Data.ID)
	if status, raw := do(t, f.srv.Client(), http.MethodPost, respond, f.otherToken, map[string]any{"action": "ACCEPT"}); status != http.StatusForbidden {
		t.Fatalf("answer by another player: %d %s, want 403", status, raw)
	}
	if status, raw := do(t, f.srv.Client(), http.MethodPost, respond, f.memberToken, map[string]any{"action": "ACCEPT"}); status != http.StatusOK {
		t.Fatalf("guest accepts: %d %s", status, raw)
	}
}

// SC-001: members and visitors cannot use any staff route of the replacement search.
func TestReplacementStaffRoutesPermissionBoundary(t *testing.T) {
	f := newPushFixture(t)
	base := fmt.Sprintf("%s/api/v1/raids/%d/attendance/", f.srv.URL, f.raidID)
	for _, route := range []struct{ method, path string }{
		{http.MethodGet, "replacement-candidates?role=HEAL&target_attendance_id=1"},
		{http.MethodGet, "replacement-requests"},
		{http.MethodPost, "replacement-requests"},
		{http.MethodPost, "replacement-manual"},
		{http.MethodPost, "replacement-requests/1/decision"},
	} {
		var body any
		if route.method == http.MethodPost {
			body = map[string]any{}
		}
		if status, raw := do(t, f.srv.Client(), route.method, base+route.path, f.memberToken, body); status != http.StatusForbidden {
			t.Errorf("member %s %s: %d %s, want 403", route.method, route.path, status, raw)
		}
		if status, raw := do(t, f.srv.Client(), route.method, base+route.path, "", body); status != http.StatusUnauthorized {
			t.Errorf("visitor %s %s: %d %s, want 401", route.method, route.path, status, raw)
		}
	}
	mine := f.srv.URL + "/api/v1/replacement-requests/mine"
	if status, _ := do(t, f.srv.Client(), http.MethodGet, mine, "", nil); status != http.StatusUnauthorized {
		t.Errorf("visitor inbox: %d, want 401", status)
	}
}
