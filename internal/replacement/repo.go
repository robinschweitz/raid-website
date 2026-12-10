package replacement

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"time"

	"github.com/uptrace/bun"

	"raid-website/internal/attendance"
	"raid-website/internal/character"
	"raid-website/internal/raid"
	"raid-website/internal/validation"
)

type candidateProfile struct {
	PlayerID        int64           `bun:"player_id"`
	PlayerName      string          `bun:"player_name"`
	PlayerRole      validation.Role `bun:"player_role"`
	PlayerActive    bool            `bun:"player_active"`
	Username        *string         `bun:"username"`
	CharacterID     int64           `bun:"character_id"`
	CharacterName   string          `bun:"character_name"`
	Class           string          `bun:"class"`
	MainSpec        string          `bun:"main_spec"`
	SecondSpec      string          `bun:"second_spec"`
	GearScore       *int            `bun:"gear_score"`
	CharacterActive bool            `bun:"character_active"`
}

type historyRow struct {
	PlayerID     int64      `bun:"player_id"`
	Appearances  int        `bun:"appearances"`
	LastPlayedAt *time.Time `bun:"last_played_at"`
}

type activeSignup struct {
	ID          int64 `bun:"id"`
	PlayerID    int64 `bun:"player_id"`
	CharacterID int64 `bun:"character_id"`
	IsWithdrawn bool  `bun:"is_withdrawn"`
}

func reserveReplacementWriter(ctx context.Context, tx bun.Tx) error {
	_, err := tx.ExecContext(ctx, "UPDATE players SET id = id WHERE id = -1")
	return err
}

func loadReplacementRequest(ctx context.Context, db bun.IDB, id int64) (*Request, error) {
	row := new(Request)
	err := db.NewSelect().Model(row).Where("replacement_request.id = ?", id).Scan(ctx)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrRequestNotFound
	}
	return row, err
}

func replacementCandidateHasSpec(ctx context.Context, db bun.IDB, raidID, playerID, characterID int64, spec string, c *character.Character) (bool, error) {
	if spec == c.MainSpec || (c.SecondSpec != "" && spec == c.SecondSpec) {
		return true, nil
	}
	benchCount, err := db.NewSelect().TableExpr("raid_attendance").
		Where("raid_id = ?", raidID).Where("player_id = ?", playerID).
		Where("character_id = ?", characterID).Where("is_bench = TRUE").
		Where("spec = ?", spec).Count(ctx)
	if err != nil {
		return false, err
	}
	if benchCount > 0 {
		return true, nil
	}
	var signup struct {
		Spec  string `bun:"spec"`
		Specs string `bun:"specs"`
	}
	err = db.NewSelect().TableExpr("raid_signups").Column("spec", "specs").
		Where("raid_id = ?", raidID).Where("player_id = ?", playerID).
		Where("character_id = ?", characterID).Where("is_withdrawn = FALSE").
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

func replacementCandidateAlreadyRostered(ctx context.Context, db bun.IDB, raidID, targetAttendanceID, playerID int64) (int64, error) {
	return db.NewSelect().TableExpr("raid_attendance").Where("raid_id = ?", raidID).
		Where("player_id = ?", playerID).Where("is_bench = FALSE").
		Where("id <> ?", targetAttendanceID).Count(ctx)
}

func replacementCandidateDeclined(ctx context.Context, db bun.IDB, raidID, playerID int64) (int, error) {
	var count int
	err := db.NewSelect().TableExpr("raid_absences").ColumnExpr("COUNT(*)").
		Where("raid_id = ?", raidID).Where("player_id = ?", playerID).
		Where("status = 'DECLINED'").Scan(ctx, &count)
	return count, err
}

func replacementActiveRequestCount(ctx context.Context, db bun.IDB, attendanceID int64) (int64, error) {
	return db.NewSelect().TableExpr("replacement_requests").Where("target_attendance_id = ?", attendanceID).
		Where("status IN (?)", bun.List([]string{string(RequestPending), string(RequestLeadDecision)})).Count(ctx)
}

func insertReplacementRequest(ctx context.Context, db bun.IDB, row *Request) error {
	_, err := db.NewInsert().Model(row).Exec(ctx)
	return err
}

func updateReplacementRequest(ctx context.Context, db bun.IDB, row *Request, columns ...string) error {
	_, err := db.NewUpdate().Model(row).Column(columns...).WherePK().Exec(ctx)
	return err
}

func expiredReplacementRequests(ctx context.Context, db bun.IDB, now time.Time, raidID *int64) ([]Request, error) {
	rows := make([]Request, 0)
	q := db.NewSelect().Model(&rows).Where("status = ?", RequestPending).Where("expires_at <= ?", now)
	if raidID != nil {
		q = q.Where("raid_id = ?", *raidID)
	}
	err := q.Order("id ASC").Scan(ctx)
	return rows, err
}

func listReplacementRequestsForRaid(ctx context.Context, db bun.IDB, raidID int64) ([]Request, error) {
	rows := make([]Request, 0)
	err := db.NewSelect().Model(&rows).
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
		OrderExpr("replacement_request.requested_at DESC, replacement_request.id DESC").Scan(ctx)
	return rows, err
}

func listMyReplacementRequests(ctx context.Context, db bun.IDB, playerID int64) ([]Request, error) {
	rows := make([]Request, 0)
	err := db.NewSelect().Model(&rows).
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
		OrderExpr("replacement_request.expires_at ASC, replacement_request.id ASC").Scan(ctx)
	return rows, err
}

func deleteReplacementBenchAttendance(ctx context.Context, tx bun.IDB, id int64) error {
	if _, err := tx.ExecContext(ctx, "DELETE FROM raid_quick_add_requests WHERE attendance_id = ?", id); err != nil {
		return err
	}
	_, err := tx.NewDelete().Model((*attendance.Attendance)(nil)).Where("id = ?", id).Exec(ctx)
	return err
}

func replacementBenchRows(ctx context.Context, db bun.IDB, raidID, playerID int64) ([]attendance.Attendance, error) {
	rows := make([]attendance.Attendance, 0)
	err := db.NewSelect().Model(&rows).Where("raid_id = ?", raidID).
		Where("player_id = ?", playerID).Where("is_bench = TRUE").Order("id ASC").Scan(ctx)
	return rows, err
}

func activeReplacementSignup(ctx context.Context, db bun.IDB, raidID, playerID, characterID int64) (*activeSignup, error) {
	row := new(activeSignup)
	err := db.NewSelect().TableExpr("raid_signups").Column("id", "player_id", "character_id", "is_withdrawn").
		Where("raid_id = ?", raidID).Where("player_id = ?", playerID).
		Where("character_id = ?", characterID).Where("is_withdrawn = FALSE").
		Limit(1).Scan(ctx, row)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	return row, err
}

func withdrawReplacementSignup(ctx context.Context, db bun.IDB, id int64, now time.Time) error {
	_, err := db.NewUpdate().Table("raid_signups").Set("is_withdrawn = TRUE").
		Set("updated_at = ?", now).Where("id = ?", id).Exec(ctx)
	return err
}

func activeReplacementRequestsForSeat(ctx context.Context, db bun.IDB, attendanceID int64) ([]Request, error) {
	rows := make([]Request, 0)
	err := db.NewSelect().Model(&rows).Where("target_attendance_id = ?", attendanceID).
		Where("status IN (?)", bun.List([]string{string(RequestPending), string(RequestLeadDecision)})).
		Order("id ASC").Scan(ctx)
	return rows, err
}

func comparableReplacementRaidIDs(ctx context.Context, db bun.IDB, current *raid.Raid) ([]int64, error) {
	query := func(seriesID *int64, instanceID *string) ([]int64, error) {
		ids := make([]int64, 0, 10)
		q := db.NewSelect().TableExpr("raids AS r").Column("r.id").
			Where("r.id <> ?", current.ID).Where("r.status = 'COMPLETED'").
			Where("r.completed_at IS NOT NULL")
		if seriesID != nil {
			q = q.Where("r.series_id = ?", *seriesID)
		} else if instanceID != nil && *instanceID != "" {
			q = q.Where("r.catalog_instance_id = ?", *instanceID)
		}
		err := q.OrderExpr("r.completed_at DESC, r.id DESC").Limit(10).Scan(ctx, &ids)
		return ids, err
	}
	if current.SeriesID != nil {
		ids, err := query(current.SeriesID, nil)
		if err != nil || len(ids) > 0 {
			return ids, err
		}
	}
	if current.CatalogInstanceID != nil && *current.CatalogInstanceID != "" {
		ids, err := query(nil, current.CatalogInstanceID)
		if err != nil || len(ids) > 0 {
			return ids, err
		}
	}
	return query(nil, nil)
}

func replacementHistoryRows(ctx context.Context, db bun.IDB, ids []int64) ([]historyRow, error) {
	rows := make([]historyRow, 0)
	if len(ids) == 0 {
		return rows, nil
	}
	err := db.NewSelect().TableExpr("raid_attendance AS a").
		ColumnExpr("a.player_id, COUNT(DISTINCT a.raid_id) AS appearances, MAX(r.completed_at) AS last_played_at").
		Join("JOIN raids AS r ON r.id = a.raid_id").
		Where("a.raid_id IN (?)", bun.List(ids)).Where("a.is_bench = FALSE").
		Group("a.player_id").Scan(ctx, &rows)
	return rows, err
}

func activeReplacementProfiles(ctx context.Context, db bun.IDB) ([]candidateProfile, error) {
	rows := make([]candidateProfile, 0)
	err := db.NewSelect().TableExpr("characters AS c").
		ColumnExpr("p.id AS player_id, p.name AS player_name, p.role AS player_role, p.active AS player_active, p.username AS username, c.id AS character_id, c.name AS character_name, c.class AS class, c.main_spec AS main_spec, c.second_spec AS second_spec, c.gear_score AS gear_score, c.active AS character_active").
		Join("JOIN players AS p ON p.id = c.player_id").
		Where("p.active = TRUE").Where("c.active = TRUE").
		OrderExpr("c.name COLLATE NOCASE ASC, c.id ASC").Scan(ctx, &rows)
	return rows, err
}

func replacementHistoryForRaid(ctx context.Context, db bun.IDB, current *raid.Raid) (map[int64]History, error) {
	ids, err := comparableReplacementRaidIDs(ctx, db, current)
	if err != nil {
		return nil, err
	}
	out := make(map[int64]History)
	rows, err := replacementHistoryRows(ctx, db, ids)
	if err != nil {
		return nil, err
	}
	for _, row := range rows {
		out[row.PlayerID] = History{Appearances: row.Appearances, LastPlayedAt: row.LastPlayedAt}
	}
	return out, nil
}
