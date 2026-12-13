package raidpermission_test

import (
	"context"
	"io/fs"
	"path/filepath"
	"sort"
	"testing"

	"raid-website/internal/db"
	"raid-website/internal/migrations"
	rp "raid-website/internal/raidpermission"
)

// The former groups split into disjoint action sets that cover every action,
// and migration 093 uses exactly these numbers (FR-1.15, ADR 130).
func TestFormerGroupsCoverEveryActionOnce(t *testing.T) {
	groups := []rp.Actions{rp.GroupRoster, rp.GroupAbsenceNotes, rp.GroupLootEP, rp.GroupPlanning}
	var union rp.Actions
	for _, group := range groups {
		if union&group != 0 {
			t.Fatalf("group %d overlaps another group", group)
		}
		union |= group
	}
	if union != rp.All {
		t.Fatalf("groups cover %d, want %d", union, rp.All)
	}
	want := map[rp.Actions]rp.Actions{rp.GroupRoster: 16369, rp.GroupLootEP: 16760836, rp.GroupPlanning: 2130706440}
	for group, value := range want {
		if group != value {
			t.Fatalf("group %d does not match migration value %d", group, value)
		}
	}
}

// Stored group grants become exactly the actions their routes guarded, so the
// migration neither widens nor narrows an existing grant; the way back keeps a
// group only when all its actions remain.
func TestMigrationExpandsStoredGroups(t *testing.T) {
	ctx := context.Background()
	database, err := db.Open(ctx, "file:"+filepath.Join(t.TempDir(), "rights.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = database.Close() })
	names, err := fs.Glob(migrations.MigrationFiles, "*.up.sql")
	if err != nil {
		t.Fatal(err)
	}
	sort.Strings(names)
	apply := func(name string) {
		t.Helper()
		content, err := migrations.MigrationFiles.ReadFile(name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := database.DB.ExecContext(ctx, string(content)); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
	}
	for _, name := range names {
		if name >= "093" {
			break
		}
		apply(name)
	}
	exec := func(query string, args ...any) {
		t.Helper()
		if _, err := database.DB.ExecContext(ctx, query, args...); err != nil {
			t.Fatalf("%s: %v", query, err)
		}
	}
	now := "2026-11-26T18:00:00Z"
	exec("INSERT INTO players (id, name, active, created_at, updated_at) VALUES (1, 'Lead', 1, ?, ?), (2, 'Help', 1, ?, ?), (3, 'Note', 1, ?, ?)", now, now, now, now, now, now)
	exec("INSERT INTO raids (id, name, raid_leader_id, status, created_at, updated_at) VALUES (4, 'ICC', 1, 'PLANNED', ?, ?)", now, now)
	exec("INSERT INTO raid_permission_policies (player_id, allowed, assigned_only) VALUES (1, 15, 1), (2, 5, 0), (3, 0, 0)")
	exec("INSERT INTO raid_substitutes (raid_id, player_id, grantor_id, allowed) VALUES (4, 2, 1, 10)")

	apply("093_series_permissions.up.sql")

	read := func(query string, args ...any) rp.Actions {
		t.Helper()
		var value rp.Actions
		if err := database.DB.QueryRowContext(ctx, query, args...).Scan(&value); err != nil {
			t.Fatal(err)
		}
		return value
	}
	policy := func(id int) rp.Actions {
		return read("SELECT allowed FROM raid_permission_policies WHERE player_id=?", id)
	}
	if got := policy(1); got != rp.All {
		t.Fatalf("all groups became %d, want %d", got, rp.All)
	}
	if got := policy(2); got != rp.GroupRoster|rp.GroupLootEP {
		t.Fatalf("roster and loot became %d", got)
	}
	if got := policy(3); got != 0 {
		t.Fatalf("no rights became %d", got)
	}
	if got := read("SELECT allowed FROM raid_substitutes WHERE raid_id=4 AND player_id=2"); got != rp.GroupAbsenceNotes|rp.GroupPlanning {
		t.Fatalf("substitute became %d", got)
	}
	if read("SELECT assigned_only FROM raid_permission_policies WHERE player_id=1") != 1 {
		t.Fatal("scope lost")
	}
	exec("UPDATE raid_permission_policies SET allowed=? WHERE player_id=3", rp.All&^rp.GroupAbsenceNotes)
	exec("UPDATE raid_permission_policies SET allowed=? WHERE player_id=2", (rp.GroupRoster|rp.GroupLootEP)&^rp.QuickAdd)
	down, err := migrations.MigrationFiles.ReadFile("093_series_permissions.down.sql")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := database.DB.ExecContext(ctx, string(down)); err != nil {
		t.Fatal(err)
	}
	if got := policy(1); got != 15 {
		t.Fatalf("down: all actions became %d", got)
	}
	if got := policy(2); got != 4 {
		t.Fatalf("down: partial roster group must be dropped, got %d", got)
	}
	if got := policy(3); got != 13 {
		t.Fatalf("down: single actions became %d, want 13", got)
	}
}
