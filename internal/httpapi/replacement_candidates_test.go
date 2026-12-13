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

	url := fmt.Sprintf("%s/api/v1/raids/%d/attendance/replacement-candidates?role=HEAL&class=Priester&spec=Disziplin&min_gear_score=5400", srv.URL, rd.ID)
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
	if status != http.StatusConflict {
		t.Fatalf("finished raid: %d, want 409", status)
	}
}
