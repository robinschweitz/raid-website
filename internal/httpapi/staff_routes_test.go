package httpapi_test

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"raid-website/internal/raid"
	rp "raid-website/internal/raidpermission"
	"raid-website/internal/validation"
)

// registeredRoutes reads the route registrations, so a new route cannot be
// forgotten by the tests below.
func registeredRoutes(t *testing.T, pattern string) []string {
	t.Helper()
	files, err := filepath.Glob("v1/*.go")
	if err != nil || len(files) == 0 {
		t.Fatalf("no handler sources: %v", err)
	}
	expression := regexp.MustCompile(pattern)
	routes := []string{}
	for _, file := range files {
		if strings.HasSuffix(file, "_test.go") {
			continue
		}
		source, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		for _, match := range expression.FindAllStringSubmatch(string(source), -1) {
			routes = append(routes, match[1])
		}
	}
	return routes
}

var pathParameter = regexp.MustCompile(`\{[^}]+\}`)

func apiErrorCode(t *testing.T, body []byte) string {
	t.Helper()
	var out struct {
		Error struct {
			Code string `json:"code"`
		} `json:"error"`
	}
	if len(body) > 0 {
		if err := json.Unmarshal(body, &out); err != nil {
			t.Fatalf("%v: %s", err, body)
		}
	}
	return out.Error.Code
}

// FR-1.11, FR-1.15: every staff route of a raid checks the account's own rights.
func TestEveryRaidStaffRouteChecksTheAccountRights(t *testing.T) {
	s, db := setupServer(t)
	c := s.Client()
	admin := seedAccount(t, db, "admin", "pw", validation.RoleAdmin)
	assistant := seedAccount(t, db, "assistant", "pw", validation.RoleRaidassistent)
	seedAccount(t, db, "member", "pw", validation.RoleMember)
	adminToken, staff, member := login(t, c, s, "admin", "pw"), login(t, c, s, "assistant", "pw"), login(t, c, s, "member", "pw")
	now := time.Now().UTC()
	start := now.Add(time.Hour)
	rd := &raid.Raid{Name: "Test", RaidLeaderID: admin, Status: validation.RaidStatusPlanned, ScheduledStart: &start, CreatedAt: now, UpdatedAt: now}
	if err := raid.NewRepo(db).Create(context.Background(), rd); err != nil {
		t.Fatal(err)
	}
	call := func(route, token string) (int, string) {
		method, path, _ := strings.Cut(route, " ")
		path = strings.Replace(path, "{id}", fmt.Sprint(rd.ID), 1)
		status, body := do(t, c, method, s.URL+pathParameter.ReplaceAllString(path, "1"), token, map[string]any{})
		return status, apiErrorCode(t, body)
	}
	setRights := func(allowed rp.Actions) {
		status, body := do(t, c, "PUT", fmt.Sprintf("%s/api/v1/players/%d/raid-permissions", s.URL, assistant), adminToken, map[string]any{"assigned_only": false, "allowed": allowed})
		if status != 200 {
			t.Fatalf("set rights: %d %s", status, body)
		}
	}
	routes := registeredRoutes(t, `HandleFunc\("([A-Z]+ /api/v1/raids/\{id\}[^"]*)", RequireRole\(validation\.RoleRaidassistent`)
	if len(routes) < 30 {
		t.Fatalf("only %d staff routes found", len(routes))
	}
	setRights(0)
	checked := routes[:0]
	for _, route := range routes {
		if strings.HasSuffix(route, "/permissions") {
			continue // shows the caller's own rights, also when there are none
		}
		checked = append(checked, route)
		if status, _ := call(route, ""); status != 401 {
			t.Errorf("%s without a session: %d", route, status)
		}
		if status, _ := call(route, member); status != 403 {
			t.Errorf("%s as member: %d", route, status)
		}
		if status, code := call(route, staff); status != 403 || code != "raid_permission_denied" {
			t.Errorf("%s without the right: %d %s", route, status, code)
		}
	}
	// A route without an action would stay closed even with every right.
	setRights(rp.All)
	for _, route := range checked {
		if _, code := call(route, staff); code == "raid_permission_denied" {
			t.Errorf("%s has no assigned action", route)
		}
	}
}

// FR-1.12: the same source appears in the view by player and the view by raid,
// and the raid's own leaders win over the leaders of its series.
func TestEffectiveRightsNameTheirSourceByPlayerAndByRaid(t *testing.T) {
	s, db := setupServer(t)
	c := s.Client()
	ctx := context.Background()
	seedAccount(t, db, "admin", "pw", validation.RoleAdmin)
	seriesLeader := seedAccount(t, db, "seriesleader", "pw", validation.RoleRaidleader)
	raidLeader := seedAccount(t, db, "raidleader", "pw", validation.RoleRaidleader)
	assistant := seedAccount(t, db, "assistant", "pw", validation.RoleRaidassistent)
	token := login(t, c, s, "admin", "pw")
	now := time.Now().UTC()
	start := now.Add(time.Hour)
	res, err := db.ExecContext(ctx, `INSERT INTO raid_series(name,raid_leader_id,weekdays,interval_weeks,start_time,timezone,created_at,updated_at) VALUES ('Thursday',?,'4',1,'20:00','Europe/Berlin',?,?)`, seriesLeader, now, now)
	if err != nil {
		t.Fatal(err)
	}
	series, err := res.LastInsertId()
	if err != nil {
		t.Fatal(err)
	}
	rd := &raid.Raid{Name: "Test", SeriesID: &series, RaidLeaderID: raidLeader, Status: validation.RaidStatusPlanned, ScheduledStart: &start, CreatedAt: now, UpdatedAt: now}
	if err := raid.NewRepo(db).Create(ctx, rd); err != nil {
		t.Fatal(err)
	}
	call := func(method, path string, body any, out any) {
		t.Helper()
		status, data := do(t, c, method, s.URL+"/api/v1/"+path, token, body)
		if status >= 300 {
			t.Fatalf("%s %s: %d %s", method, path, status, data)
		}
		if out != nil {
			if err := json.Unmarshal(data, out); err != nil {
				t.Fatal(err)
			}
		}
	}
	expect := func(player int64, source string, allowed rp.Actions) {
		t.Helper()
		var byRaid struct {
			Data struct {
				Team []struct {
					ID        int64
					Effective rp.Effective
				}
			}
		}
		call("GET", fmt.Sprintf("raids/%d/permissions", rd.ID), nil, &byRaid)
		var byPlayer struct {
			Data []struct{ Rights rp.Effective }
		}
		call("GET", fmt.Sprintf("players/%d/raid-permissions/overview", player), nil, &byPlayer)
		want := rp.Effective{Allowed: allowed, Source: source}
		if len(byPlayer.Data) != 1 || byPlayer.Data[0].Rights != want {
			t.Errorf("by player: got %+v, want %+v", byPlayer.Data, want)
		}
		for _, row := range byRaid.Data.Team {
			if row.ID == player {
				if row.Effective != want {
					t.Errorf("by raid: got %+v, want %+v", row.Effective, want)
				}
				return
			}
		}
		t.Errorf("player %d is missing in the raid view", player)
	}
	limit := func(player int64, allowed rp.Actions) {
		call("PUT", fmt.Sprintf("players/%d/raid-permissions", player), map[string]any{"assigned_only": true, "allowed": allowed}, nil)
	}
	expect(assistant, "role", rp.All)
	limit(seriesLeader, rp.All)
	limit(raidLeader, rp.LootEP)
	limit(assistant, rp.LootEP|rp.Roster)
	expect(seriesLeader, "outside_scope", 0)
	expect(raidLeader, "policy", rp.LootEP)
	expect(assistant, "outside_scope", 0)
	call("PUT", fmt.Sprintf("raids/%d/substitutes/%d", rd.ID, assistant), map[string]any{"allowed": rp.LootEP}, nil)
	expect(assistant, "substitute", rp.LootEP)
	call("PUT", fmt.Sprintf("raid-series/%d/permissions/%d", series, assistant), map[string]any{"allow": rp.AddKill, "deny": 0}, nil)
	expect(assistant, "series", rp.LootEP|rp.AddKill)
}
