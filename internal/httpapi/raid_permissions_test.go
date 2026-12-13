package httpapi_test

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"testing"
	"time"

	"raid-website/internal/raid"
	rp "raid-website/internal/raidpermission"
	"raid-website/internal/validation"
)

func TestRaidSubstituteScopeAndEligibility(t *testing.T) {
	s, db := setupServer(t)
	c := s.Client()
	seedAccount(t, db, "admin", "pw", validation.RoleAdmin)
	leader := seedAccount(t, db, "leader", "pw", validation.RoleRaidleader)
	assistant := seedAccount(t, db, "assistant", "pw", validation.RoleRaidassistent)
	member := seedAccount(t, db, "member", "pw", validation.RoleMember)
	guest := seedAccount(t, db, "guest", "pw", validation.RoleGuest)
	inactive := seedAccount(t, db, "inactive", "pw", validation.RoleRaidleader)
	ctx := context.Background()
	if _, err := db.ExecContext(ctx, "UPDATE players SET active=0 WHERE id=?", inactive); err != nil {
		t.Fatal(err)
	}
	admin, lead, sub := login(t, c, s, "admin", "pw"), login(t, c, s, "leader", "pw"), login(t, c, s, "assistant", "pw")
	now := time.Now().UTC()
	start := now.Add(time.Hour)
	makeRaid := func(name string, owner int64) string {
		r := &raid.Raid{Name: name, RaidLeaderID: owner, Status: validation.RaidStatusPlanned, ScheduledStart: &start, CreatedAt: now, UpdatedAt: now}
		if err := raid.NewRepo(db).Create(ctx, r); err != nil {
			t.Fatal(err)
		}
		return fmt.Sprintf("/api/v1/raids/%d", r.ID)
	}
	own, other := makeRaid("Own", leader), makeRaid("Other", member)
	check := func(method, path, token string, body any, want int) string {
		t.Helper()
		status, data := do(t, c, method, s.URL+path, token, body)
		if status != want {
			t.Fatalf("%s %s: got %d, want %d: %s", method, path, status, want, data)
		}
		return string(data)
	}
	set := func(id int64, bits int) {
		check("PUT", fmt.Sprintf("/api/v1/players/%d/raid-permissions", id), admin, map[string]any{"assigned_only": true, "allowed": bits}, 200)
	}
	set(leader, 3)
	const overview = "/api/v1/raid-permissions"
	check("GET", overview, "", nil, 401)
	check("GET", overview, lead, nil, 403)
	var team struct {
		Data []struct {
			ID           int64
			Allowed      int
			AssignedOnly bool `json:"assigned_only"`
		}
	}
	if err := json.Unmarshal([]byte(check("GET", overview, admin, nil, 200)), &team); err != nil {
		t.Fatal(err)
	}
	if len(team.Data) != 2 || team.Data[0].ID != assistant || team.Data[0].Allowed != int(rp.All) || team.Data[0].AssignedOnly || team.Data[1].ID != leader || team.Data[1].Allowed != 3 || !team.Data[1].AssignedOnly {
		t.Fatalf("unexpected policies: %+v", team.Data)
	}
	set(assistant, 15)
	note := fmt.Sprintf("/absences/%d", member)
	check("PUT", own+note, admin, map[string]any{"reason": "privat"}, 200)
	if strings.Contains(check("GET", own+"/signups", sub, nil, 200), "privat") {
		t.Fatal("private note exposed before grant")
	}
	path := func(base string, id int64) string { return fmt.Sprintf("%s/substitutes/%d", base, id) }
	grant := func(bits int) any { return map[string]int{"allowed": bits} }
	check("PUT", path(own, member), lead, grant(1), 400)
	check("PUT", path(own, guest), lead, grant(1), 400)
	check("PUT", path(own, inactive), lead, grant(1), 404)
	check("PUT", path(other, assistant), lead, grant(1), 403)
	check("PUT", path(own, assistant), lead, grant(4), 403)
	check("PUT", path(own, assistant), lead, grant(3), 204)
	if !strings.Contains(check("GET", own+"/signups", sub, nil, 200), "privat") {
		t.Fatal("delegated reader did not receive note")
	}
	check("GET", own+"/permissions", lead, nil, 200)
	check("PUT", own+note, sub, map[string]any{"status": "TENTATIVE"}, 200)
	check("PUT", other+note, sub, map[string]any{}, 403)
	check("POST", own+"/loot", sub, map[string]any{}, 403)
	check("POST", own+"/addon-loot-import", sub, map[string]any{}, 403)
	check("POST", own+"/cancel", sub, map[string]any{}, 403)
	set(leader, 2)
	check("PUT", own+note, sub, map[string]any{}, 403)
	check("PUT", path(own, assistant), lead, grant(0), 204)
	if body := check("GET", own+"/permissions", sub, nil, 200); !strings.Contains(body, "outside_scope") {
		t.Fatalf("revoked grant still effective: %s", body)
	}
	// The assistant has no roster rights outside assigned raids. An admin can
	// grant just that action in a series without adding them as a leader.
	res, err := db.ExecContext(ctx, `INSERT INTO raid_series(name,raid_leader_id,weekdays,interval_weeks,start_time,timezone,created_at,updated_at) VALUES ('Thursday',?,'4',1,'20:00','Europe/Berlin',?,?)`, leader, now, now)
	if err != nil {
		t.Fatal(err)
	}
	series, err := res.LastInsertId()
	if err != nil {
		t.Fatal(err)
	}
	_, err = db.ExecContext(ctx, "UPDATE raids SET series_id=? WHERE name='Own'", series)
	if err != nil {
		t.Fatal(err)
	}
	rules := fmt.Sprintf("/api/v1/raid-series/%d/permissions", series)
	rule := func(allow, deny int) any { return map[string]int{"allow": allow, "deny": deny} }
	setRule := func(id int64, token string, allow, deny, status int) {
		t.Helper()
		check("PUT", fmt.Sprintf("%s/%d", rules, id), token, rule(allow, deny), status)
	}
	set(assistant, 0)
	setRule(assistant, lead, 1, 0, 403)
	setRule(member, admin, 1, 0, 400)
	setRule(assistant, admin, 1, 1, 400)
	setRule(assistant, admin, int(rp.All)+1, 0, 400)
	check("GET", rules, sub, nil, 403)
	setRule(assistant, admin, 1, 0, 204)
	check("PUT", own+note, sub, map[string]any{}, 200)
	check("PUT", other+note, sub, map[string]any{}, 403)
	check("POST", own+"/loot", sub, map[string]any{}, 403)
	set(leader, 15)
	setRule(leader, admin, 0, 1, 204)
	check("PUT", own+note, lead, map[string]any{}, 403)
	check("PUT", path(own, assistant), lead, grant(1), 403)
	setRule(leader, admin, 0, 0, 204)
	check("PUT", own+note, lead, map[string]any{}, 200)
	setRule(assistant, admin, 0, 0, 204)
	check("PUT", own+note, sub, map[string]any{}, 403)
	// A single action can be granted without the rest of its former group (FR-1.15).
	check("PUT", fmt.Sprintf("/api/v1/players/%d/raid-permissions", assistant), admin, map[string]any{"assigned_only": false, "allowed": int(rp.PreviewArchive)}, 200)
	check("GET", own+"/archive-preview", sub, nil, 200)
	check("POST", own+"/loot", sub, map[string]any{}, 403)
	check("POST", own+"/kills", sub, map[string]any{}, 403)
	check("PUT", fmt.Sprintf("/api/v1/players/%d/raid-permissions", assistant), admin, map[string]any{"assigned_only": false, "allowed": int(rp.All) + 1}, 400)
}
