package accountmerge

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	"github.com/uptrace/bun"

	"raid-website/internal/attendance"
	"raid-website/internal/character"
	"raid-website/internal/db"
	"raid-website/internal/raid"
	"raid-website/internal/migrations"
	"raid-website/internal/player"
	"raid-website/internal/validation"
)

func setupDB(t *testing.T) *bun.DB {
	t.Helper()
	ctx := context.Background()
	dsn := "file:" + filepath.Join(t.TempDir(), "test.db") + "?_pragma=foreign_keys(1)&_pragma=busy_timeout(5000)&_pragma=journal_mode(WAL)"
	bdb, err := db.Open(ctx, dsn)
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	t.Cleanup(func() { _ = bdb.Close() })
	m, err := migrations.NewMigrator(bdb.DB)
	if err != nil {
		t.Fatalf("migrator: %v", err)
	}
	if _, err := m.Migrate(ctx); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	return bdb.DB
}

// AC-05: a failure half-way leaves every row as it was.
func TestReqPrivacy011_AC05(t *testing.T) {
	ctx := context.Background()
	bdb := setupDB(t)
	now := time.Now().UTC()
	uname := "rollback-user"
	admin := &player.Player{Name: "admin", Role: validation.RoleAdmin, Active: true, CreatedAt: now, UpdatedAt: now}
	target := &player.Player{Name: "Original", Username: &uname, PasswordHash: "hash", Role: validation.RoleMember, Active: true, CreatedAt: now, UpdatedAt: now}
	for _, p := range []*player.Player{admin, target} {
		if err := player.NewRepo(bdb).Create(ctx, p); err != nil {
			t.Fatalf("create player: %v", err)
		}
	}
	if _, err := bdb.ExecContext(ctx, "INSERT INTO sessions (token_hash, player_id, created_at, expires_at, last_seen_at) VALUES ('t', ?, ?, ?, ?)", target.ID, now, now.Add(time.Hour), now); err != nil {
		t.Fatalf("seed session: %v", err)
	}
	// Breaking a later step makes the operation fail after the sessions were deleted.
	if _, err := bdb.ExecContext(ctx, "ALTER TABLE login_attempts RENAME TO login_attempts_broken"); err != nil {
		t.Fatalf("break table: %v", err)
	}

	if err := NewService(NewRepo(bdb)).Anonymise(ctx, target.ID, admin.ID, ""); err == nil {
		t.Fatal("anonymise succeeded despite the failure")
	}
	got, err := player.NewRepo(bdb).Get(ctx, target.ID)
	if err != nil || got.Name != "Original" || got.Username == nil || got.PasswordHash != "hash" {
		t.Fatalf("player changed: %+v, %v", got, err)
	}
	var sessions, audits int
	if err := bdb.NewSelect().TableExpr("sessions").ColumnExpr("COUNT(*)").Where("player_id = ?", target.ID).Scan(ctx, &sessions); err != nil || sessions != 1 {
		t.Fatalf("sessions = %d, %v", sessions, err)
	}
	if err := bdb.NewSelect().TableExpr("audit_log").ColumnExpr("COUNT(*)").Where("action = ?", AnonymiseAction).Scan(ctx, &audits); err != nil || audits != 0 {
		t.Fatalf("audits = %d, %v", audits, err)
	}
}

func TestAccountMergeMovesReplacementReferencesAndExportsHistory(t *testing.T) {
	ctx := context.Background()
	bdb := setupDB(t)
	now := time.Now().UTC()
	admin := &player.Player{Name: "MergeAdmin", Role: validation.RoleAdmin, Active: true, CreatedAt: now, UpdatedAt: now}
	source := &player.Player{Name: "MergeSource", Role: validation.RoleMember, Active: true, CreatedAt: now, UpdatedAt: now}
	target := &player.Player{Name: "MergeTarget", Role: validation.RoleMember, Active: true, CreatedAt: now, UpdatedAt: now}
	players := player.NewRepo(bdb)
	for _, p := range []*player.Player{admin, source, target} {
		if err := players.Create(ctx, p); err != nil {
			t.Fatal(err)
		}
	}
	characterRow := &character.Character{
		PlayerID: source.ID, Name: "SourceMage", Class: "Magier", MainSpec: "Feuer",
		Active: true, CreatedAt: now, UpdatedAt: now,
	}
	if err := character.NewRepo(bdb).Create(ctx, characterRow); err != nil {
		t.Fatal(err)
	}
	start := now.Add(time.Hour)
	raidRow := &raid.Raid{Name: "Merge replacement", RaidLeaderID: admin.ID, Status: validation.RaidStatusPlanned, ScheduledStart: &start, CreatedAt: now, UpdatedAt: now}
	if err := raid.NewRepo(bdb).Create(ctx, raidRow); err != nil {
		t.Fatal(err)
	}
	seat := &attendance.Attendance{
		RaidID: raidRow.ID, PlayerID: source.ID, CharacterID: characterRow.ID,
		CharacterName: characterRow.Name, Class: characterRow.Class, Spec: characterRow.MainSpec,
		Role: validation.RoleDD, CreatedAt: now, UpdatedAt: now,
	}
	if err := attendance.NewRepo(bdb).Create(ctx, seat); err != nil {
		t.Fatal(err)
	}
	if _, err := bdb.ExecContext(ctx, `
		INSERT INTO replacement_requests (
			raid_id, target_attendance_id, target_player_id, target_character_id,
			candidate_player_id, candidate_character_id, candidate_spec, candidate_role,
			status, requested_at, expires_at, decision_by_player_id, decision_note,
			created_by_player_id, created_at, updated_at
		) VALUES (?, ?, ?, ?, ?, ?, 'Feuer', 'DD', 'DECLINED', ?, ?, ?, 'reviewed', ?, ?, ?)
	`, raidRow.ID, seat.ID, source.ID, characterRow.ID, source.ID, characterRow.ID,
		now, now.Add(15*time.Minute), source.ID, source.ID, now, now); err != nil {
		t.Fatal(err)
	}

	if err := NewService(NewRepo(bdb)).Merge(ctx, target.ID, source.ID, admin.ID, "Doppelte Konten zusammengeführt"); err != nil {
		t.Fatalf("merge with replacement request history: %v", err)
	}

	var targetPlayerID, candidatePlayerID, creatorPlayerID int64
	var decisionPlayerID int64
	var targetCharacterID, candidateCharacterID int64
	err := bdb.QueryRowContext(ctx, `
		SELECT target_player_id, candidate_player_id, created_by_player_id,
		       decision_by_player_id, target_character_id, candidate_character_id
		FROM replacement_requests WHERE raid_id = ?
	`, raidRow.ID).Scan(&targetPlayerID, &candidatePlayerID, &creatorPlayerID, &decisionPlayerID, &targetCharacterID, &candidateCharacterID)
	if err != nil {
		t.Fatal(err)
	}
	if targetPlayerID != target.ID || candidatePlayerID != target.ID || creatorPlayerID != target.ID || decisionPlayerID != target.ID {
		t.Fatalf("replacement player references not moved to target account: target=%d candidate=%d creator=%d decision=%d", targetPlayerID, candidatePlayerID, creatorPlayerID, decisionPlayerID)
	}
	if targetCharacterID != characterRow.ID || candidateCharacterID != characterRow.ID {
		t.Fatalf("replacement character history unexpectedly changed: target=%d candidate=%d", targetCharacterID, candidateCharacterID)
	}
	if _, err := players.Get(ctx, source.ID); err == nil {
		t.Fatal("source player was not deleted after moving replacement references")
	}
	sections, err := NewRepo(bdb).ExportSections(ctx, target.ID)
	if err != nil {
		t.Fatalf("export replacement request history: %v", err)
	}
	if rows := sections["replacement_requests"]; len(rows) != 1 {
		t.Fatalf("replacement request missing from personal data export: %#v", rows)
	}
}
