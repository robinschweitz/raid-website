package raid

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/uptrace/bun"

	"raid-website/internal/audit"
	"raid-website/internal/lootcatalog"
	"raid-website/internal/player"
	"raid-website/internal/raidseries"
	"raid-website/internal/validation"
)

type Repo struct {
	db bun.IDB
}

func NewRepo(db bun.IDB) *Repo {
	return &Repo{db: db}
}

func (r *Repo) WithTx(tx bun.Tx) *Repo {
	return &Repo{db: tx}
}

// Audit records a raid lifecycle change in the same transaction.
func (r *Repo) Audit(ctx context.Context, actorID, raidID int64, action string, before, after *Raid) error {
	return r.AuditReason(ctx, actorID, raidID, action, before, after, "")
}

// AuditReason records a raid change with the reason an archived raid requires.
func (r *Repo) AuditReason(ctx context.Context, actorID, raidID int64, action string, before, after *Raid, reason string) error {
	var b, a any
	if before != nil {
		b = before
	}
	if after != nil {
		a = after
	}
	return audit.NewRepo(r.db).Record(ctx, actorID, "raid", raidID, action, b, a, reason)
}

// OpenSignups enables signups for a raid; raids planned from a series open
// their signup right away (ADR 078).
func (r *Repo) OpenSignups(ctx context.Context, raidID int64) error {
	_, err := r.db.ExecContext(ctx, "INSERT INTO raid_signup_settings (raid_id, is_enabled) VALUES (?, TRUE) ON CONFLICT(raid_id) DO UPDATE SET is_enabled = TRUE", raidID)
	return err
}

// Catalog binds catalog validation to the lifecycle transaction.
func (r *Repo) Catalog() *lootcatalog.Service {
	return lootcatalog.NewService(lootcatalog.NewRepo(r.db))
}

func (r *Repo) InTransaction(ctx context.Context, fn func(*Repo) error) error {
	return r.db.RunInTx(ctx, nil, func(ctx context.Context, tx bun.Tx) error {
		repo := r.WithTx(tx)
		if err := repo.SerializeLifecycle(ctx); err != nil {
			return err
		}
		return fn(repo)
	})
}

// SerializeLifecycle acquires SQLite's writer reservation before any lifecycle reads.
func (r *Repo) SerializeLifecycle(ctx context.Context) error {
	_, err := r.db.NewUpdate().Table("raids").Set("id = id").Where("1 = 0").Exec(ctx)
	return err
}

func (r *Repo) Successor(ctx context.Context, id int64) (*Raid, error) {
	rd := new(Raid)
	err := r.db.NewSelect().Model(rd).Where("previous_raid_id = ?", id).Scan(ctx)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	return rd, err
}

// FindOccurrence resolves a configured occurrence without changing manually planned data.
func (r *Repo) FindOccurrence(ctx context.Context, seriesID int64, scheduledStart time.Time) (*Raid, error) {
	rd := new(Raid)
	err := r.db.NewSelect().Model(rd).Where("series_id = ?", seriesID).Where("scheduled_start = ?", scheduledStart.UTC()).Scan(ctx)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return rd, nil
}

// LinkSuccessor changes only the linkage, preserving every field of a preplanned raid.
func (r *Repo) LinkSuccessor(ctx context.Context, id, previousRaidID int64) error {
	result, err := r.db.NewUpdate().Table("raids").Set("previous_raid_id = ?", previousRaidID).
		Where("id = ?", id).Where("previous_raid_id IS NULL OR previous_raid_id = ?", previousRaidID).Exec(ctx)
	if err != nil {
		if strings.Contains(err.Error(), "UNIQUE constraint failed: raids.previous_raid_id") {
			return errors.Join(ErrOccurrenceConflict, err)
		}
		return err
	}
	count, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if count != 1 {
		return ErrOccurrenceConflict
	}
	return nil
}

func (r *Repo) RequireActor(ctx context.Context, actorID int64) error {
	_, err := player.NewRepo(r.db).Get(ctx, actorID)
	if errors.Is(err, sql.ErrNoRows) {
		return ErrActorNotFound
	}
	return err
}

func (r *Repo) Create(ctx context.Context, rd *Raid) error {
	// EP pool and award keep their column defaults; SetEP writes them (ADR 113).
	_, err := r.db.NewInsert().Model(rd).ExcludeColumn("ep_pool_id", "ep_award").Exec(ctx)
	if err != nil && (strings.Contains(err.Error(), "UNIQUE constraint failed: raids.series_id, raids.scheduled_start") || strings.Contains(err.Error(), "UNIQUE constraint failed: raids.previous_raid_id")) {
		return errors.Join(ErrOccurrenceConflict, err)
	}
	return err
}

// MaxID returns the highest raid ID, or 0 without raids. Comparing it before
// and after a write tells whether the write created raids (FR-32.2).
// ExtraLeaders lists the raid leaders after raids.raid_leader_id, in order (ADR 109).
func (r *Repo) ExtraLeaders(ctx context.Context, raidID int64) ([]int64, error) {
	ids := []int64{}
	err := r.db.NewSelect().Table("raid_leaders").Column("player_id").Where("raid_id = ?", raidID).Order("position ASC").Scan(ctx, &ids)
	return ids, err
}

// ReplaceExtraLeaders stores the raid leaders after the first one.
func (r *Repo) ReplaceExtraLeaders(ctx context.Context, raidID int64, playerIDs []int64) error {
	if _, err := r.db.NewDelete().Table("raid_leaders").Where("raid_id = ?", raidID).Exec(ctx); err != nil {
		return err
	}
	for position, playerID := range playerIDs {
		if _, err := r.db.ExecContext(ctx, "INSERT INTO raid_leaders (raid_id, player_id, position) VALUES (?, ?, ?)", raidID, playerID, position+1); err != nil {
			return err
		}
	}
	return nil
}

// CopySeriesLeaders gives a raid created from a series the series' leaders. The
// raid's own first leader stays first; the others follow in series order (ADR 112).
func (r *Repo) CopySeriesLeaders(ctx context.Context, rd *Raid, seriesLeaderIDs []int64) error {
	extra := []int64{}
	for _, id := range seriesLeaderIDs {
		if id != rd.RaidLeaderID {
			extra = append(extra, id)
		}
	}
	return r.ReplaceExtraLeaders(ctx, rd.ID, extra)
}

// CopySeriesEP gives a raid the EP pool and award of its series (FR-16.11).
func (r *Repo) CopySeriesEP(ctx context.Context, rd *Raid, series *raidseries.Series) error {
	return r.SetEP(ctx, rd, series.EPPoolID, series.EPAward)
}

// SetEP stores a raid's EP pool and award.
func (r *Repo) SetEP(ctx context.Context, rd *Raid, poolID *int64, award int) error {
	if _, err := r.db.NewUpdate().Table("raids").Set("ep_pool_id = ?", poolID).Set("ep_award = ?", award).Where("id = ?", rd.ID).Exec(ctx); err != nil {
		return fmt.Errorf("set raid %d EP pool: %w", rd.ID, err)
	}
	rd.EPPoolID, rd.EPAward = poolID, award
	return nil
}

// LoadEP reads the stored EP pool and award back into rd after an insert,
// because the columns are scan-only and fall back to their defaults.
func (r *Repo) LoadEP(ctx context.Context, rd *Raid) error {
	return r.db.NewSelect().Table("raids").Column("ep_pool_id", "ep_award").Where("id = ?", rd.ID).Scan(ctx, &rd.EPPoolID, &rd.EPAward)
}

// ActivePlayerExists reports whether a raid leader candidate is an active player.
func (r *Repo) ActivePlayerExists(ctx context.Context, playerID int64) (bool, error) {
	return r.db.NewSelect().Table("players").Where("id = ? AND active = TRUE", playerID).Exists(ctx)
}

func (r *Repo) MaxID(ctx context.Context) (int64, error) {
	var id int64
	err := r.db.NewSelect().Model((*Raid)(nil)).ColumnExpr("COALESCE(MAX(id), 0)").Scan(ctx, &id)
	return id, err
}

func (r *Repo) Get(ctx context.Context, id int64) (*Raid, error) {
	rd := new(Raid)
	err := r.db.NewSelect().Model(rd).Where("id = ?", id).Scan(ctx)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, errors.Join(ErrNotFound, err)
	}
	if err != nil {
		return nil, err
	}
	return rd, nil
}

// List always includes historical raids; the existing filter argument is no longer applied.
func (r *Repo) List(ctx context.Context, _ bool) ([]Raid, error) {
	var rs []Raid
	q := r.db.NewSelect().Model(&rs)
	err := q.Order("scheduled_start DESC").Scan(ctx)
	if err != nil {
		return nil, err
	}
	return rs, nil
}

func (r *Repo) Update(ctx context.Context, rd *Raid) error {
	_, err := r.db.NewUpdate().Model(rd).ExcludeColumn("ep_pool_id", "ep_award").WherePK().Exec(ctx)
	if err != nil && (strings.Contains(err.Error(), "UNIQUE constraint failed: raids.series_id, raids.scheduled_start") || strings.Contains(err.Error(), "UNIQUE constraint failed: raids.previous_raid_id")) {
		return errors.Join(ErrOccurrenceConflict, err)
	}
	return err
}

func (r *Repo) ListBySeries(ctx context.Context, seriesID int64) ([]Raid, error) {
	var rs []Raid
	err := r.db.NewSelect().Model(&rs).Where("series_id = ?", seriesID).Order("scheduled_start ASC").Scan(ctx)
	if err != nil {
		return nil, err
	}
	return rs, nil
}

func (r *Repo) FindByName(ctx context.Context, name string) (*Raid, error) {
	rd := new(Raid)
	err := r.db.NewSelect().Model(rd).Where("name = ?", name).Order("id ASC").Limit(1).Scan(ctx)
	if err != nil {
		return nil, err
	}
	return rd, nil
}

// ListOpenBySeries lists the planned or open, unarchived raids of a series.
func (r *Repo) ListOpenBySeries(ctx context.Context, seriesID int64) ([]Raid, error) {
	rs := []Raid{}
	err := r.db.NewSelect().Model(&rs).Where("series_id = ?", seriesID).
		Where("archived_at IS NULL").
		Where("status IN (?)", bun.List([]validation.RaidStatus{validation.RaidStatusPlanned, validation.RaidStatusOpen})).
		Order("id ASC").Scan(ctx)
	return rs, err
}
