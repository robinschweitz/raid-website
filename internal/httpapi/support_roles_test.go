package httpapi_test

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"raid-website/internal/auth"
	"raid-website/internal/character"
	"raid-website/internal/raid"
	"raid-website/internal/validation"
)

// The ordinary player actions an Admin may take for a player (FR-2.15). Every
// other write, including a new one, stays closed in the player view.
var delegableWrites = []string{
	"PUT /api/v1/raids/{id}/signups",
	"POST /api/v1/raids/{id}/signups/{signupID}/withdraw",
	"PUT /api/v1/raids/{id}/absences/{playerID}",
	"DELETE /api/v1/raids/{id}/absences/{playerID}",
	"POST /api/v1/players/{id}/locks",
	"POST /api/v1/players/{id}/locks/{lockID}/cancel",
	"POST /api/v1/characters/{id}/wishlist/items",
	"PUT /api/v1/characters/{id}/wishlist/items/{itemID}",
	"DELETE /api/v1/characters/{id}/wishlist/items/{itemID}",
	"PUT /api/v1/characters/{id}/specs",
	"POST /api/v1/characters/{id}/reload-profile",
	// These two control the view itself.
	"POST /api/v1/support/write",
	"POST /api/v1/support/end",
}

func TestSupportViewRolesActionsAndAudit(t *testing.T) {
	s, db := setupServer(t)
	c := s.Client()
	ctx := context.Background()
	admin := seedAccount(t, db, "support", "pw", validation.RoleAdmin)
	target := seedAccount(t, db, "target", "pw", validation.RoleRaidassistent)
	other := seedAccount(t, db, "other", "pw", validation.RoleMember)
	seedAccount(t, db, "leader", "pw", validation.RoleRaidleader)
	token := login(t, c, s, "support", "pw")
	now := time.Now().UTC()
	start := now.Add(time.Hour)
	rd := &raid.Raid{Name: "Test", RaidLeaderID: admin, Status: validation.RaidStatusPlanned, ScheduledStart: &start, CreatedAt: now, UpdatedAt: now}
	if err := raid.NewRepo(db).Create(ctx, rd); err != nil {
		t.Fatal(err)
	}
	newCharacter := func(player int64, name string) int64 {
		ch := character.Character{PlayerID: player, Name: name, Class: "Magier", MainSpec: "Feuer", Active: true, CreatedAt: now, UpdatedAt: now}
		if err := character.NewRepo(db).Create(ctx, &ch); err != nil {
			t.Fatal(err)
		}
		return ch.ID
	}
	own, foreign := newCharacter(target, "Eigen"), newCharacter(other, "Fremd")

	view := ""
	call := func(method, path, session string, body any) (int, []byte) {
		t.Helper()
		payload, err := json.Marshal(body)
		if err != nil {
			t.Fatal(err)
		}
		req, err := http.NewRequest(method, s.URL+path, bytes.NewReader(payload))
		if err != nil {
			t.Fatal(err)
		}
		if session != "" {
			req.AddCookie(&http.Cookie{Name: auth.CookieName, Value: session})
		}
		if view != "" {
			req.Header.Set("X-Player-View", view)
		}
		addCSRF(req)
		res, err := c.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = res.Body.Close() }()
		data, err := io.ReadAll(res.Body)
		if err != nil {
			t.Fatal(err)
		}
		return res.StatusCode, data
	}
	want := func(method, path string, body any, status int, code string) {
		t.Helper()
		got, data := call(method, path, token, body)
		if got != status || apiErrorCode(t, data) != code {
			t.Fatalf("%s %s: got %d %s, want %d %s", method, path, got, data, status, code)
		}
	}

	begin := map[string]any{"player_id": target}
	if status, _ := call("POST", "/api/v1/support/start", "", begin); status != 401 {
		t.Fatalf("start without a session: %d", status)
	}
	for _, name := range []string{"other", "target", "leader"} {
		if status, _ := call("POST", "/api/v1/support/start", login(t, c, s, name, "pw"), begin); status != 403 {
			t.Fatalf("start as %s: %d", name, status)
		}
	}
	status, data := call("POST", "/api/v1/support/start", token, begin)
	var started struct{ Data struct{ ID string } }
	if err := json.Unmarshal(data, &started); err != nil || status != 201 || started.Data.ID == "" {
		t.Fatalf("start: %d %s", status, data)
	}
	view = started.Data.ID

	absence := fmt.Sprintf("/api/v1/raids/%d/absences/%d", rd.ID, target)
	wishlist := func(characterID int64) string {
		return fmt.Sprintf("/api/v1/characters/%d/wishlist/items", characterID)
	}
	item := map[string]any{"item_id": "50415", "item_name": "Bryntroll", "priority": 1}
	want("PUT", absence, map[string]any{}, 403, "support_forbidden")
	want("POST", wishlist(own), item, 403, "support_forbidden")
	want("POST", "/api/v1/support/write", nil, 204, "")

	// Writing is open now, but only for the listed player actions.
	writes := registeredRoutes(t, `HandleFunc\("((?:POST|PUT|PATCH|DELETE) /api/v1/[^"]+)"`)
	if len(writes) < 80 {
		t.Fatalf("only %d writes found", len(writes))
	}
	for _, route := range delegableWrites {
		if !slices.Contains(writes, route) {
			t.Errorf("%s is no longer registered", route)
		}
	}
	for _, route := range writes {
		if slices.Contains(delegableWrites, route) {
			continue
		}
		method, path, _ := strings.Cut(route, " ")
		status, data := call(method, pathParameter.ReplaceAllString(path, "1"), token, map[string]any{})
		if status != 403 || apiErrorCode(t, data) != "support_forbidden" {
			t.Errorf("%s is open in the player view: %d %s", route, status, data)
		}
	}

	// The staff role of the represented player does not reach other players.
	want("PUT", fmt.Sprintf("/api/v1/raids/%d/absences/%d", rd.ID, other), map[string]any{}, 403, "support_forbidden")
	want("POST", wishlist(foreign), item, 403, "support_forbidden")
	if status, data := call("POST", fmt.Sprintf("/api/v1/players/%d/locks", other), token, map[string]any{"raid_id": rd.ID, "item_name": "Bryntroll"}); status != 403 {
		t.Errorf("lock for another player: %d %s", status, data)
	}
	want("PUT", absence, map[string]any{}, 200, "")
	want("POST", wishlist(own), item, 201, "")
	want("PUT", fmt.Sprintf("/api/v1/characters/%d/specs", own), map[string]any{"main_spec": "Frost", "second_spec": ""}, 200, "")
	want("POST", "/api/v1/support/end", nil, 204, "")

	entries := map[string]int{}
	rows, err := db.QueryContext(ctx, "SELECT entity_type || ':' || action FROM audit_log WHERE actor_id = ? AND represented_player_id = ?", admin, target)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = rows.Close() }()
	for rows.Next() {
		var key string
		if err := rows.Scan(&key); err != nil {
			t.Fatal(err)
		}
		entries[key]++
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	if len(entries) != 3 {
		t.Errorf("each of the three changes needs one entry naming both people: %v", entries)
	}
	for _, action := range []string{"support_view_started", "support_write_enabled", "support_view_ended"} {
		var count int
		if err := db.QueryRowContext(ctx, "SELECT count(*) FROM audit_log WHERE actor_id = ? AND entity_id = ? AND action = ?", admin, fmt.Sprint(target), action).Scan(&count); err != nil || count != 1 {
			t.Errorf("%s: %d entries, %v", action, count, err)
		}
	}
}

// SC-040: without a second factor an Admin cannot start the player view.
func TestSupportViewNeedsTheSecondFactor(t *testing.T) {
	s, db := setupServer(t)
	c := s.Client()
	seedAccount(t, db, "support", "pw", validation.RoleAdmin)
	target := seedAccount(t, db, "target", "pw", validation.RoleMember)
	token := login(t, c, s, "support", "pw")
	if _, err := db.ExecContext(context.Background(), "DELETE FROM player_mfa_settings"); err != nil {
		t.Fatal(err)
	}
	status, body := do(t, c, "POST", s.URL+"/api/v1/support/start", token, map[string]any{"player_id": target})
	if status != 403 || apiErrorCode(t, body) != "mfa_setup_required" {
		t.Fatalf("got %d %s", status, body)
	}
}
