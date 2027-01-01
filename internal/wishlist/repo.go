package wishlist

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"time"

	"github.com/uptrace/bun"

	"raid-website/internal/audit"
)

// Repo owns wishlist persistence.
type Repo struct {
	db bun.IDB
}

// NewRepo constructs a wishlist repository.
func NewRepo(db bun.IDB) *Repo {
	return &Repo{db: db}
}

// WithTx binds the repository to a transaction.
func (r *Repo) WithTx(tx bun.Tx) *Repo {
	return &Repo{db: tx}
}

// inTransaction runs fn with a repository bound to one transaction, so a
// wishlist change and its audit entry are written together.
func (r *Repo) inTransaction(ctx context.Context, fn func(*Repo) error) error {
	if _, bound := r.db.(bun.Tx); bound {
		return fn(r)
	}
	return r.db.RunInTx(ctx, nil, func(ctx context.Context, tx bun.Tx) error {
		return fn(r.WithTx(tx))
	})
}

func (r *Repo) get(ctx context.Context, charID int64, itemID string) (*Wish, error) {
	wish := &Wish{}
	err := r.db.NewSelect().Model(wish).Where("character_id = ? AND item_id = ?", charID, itemID).Scan(ctx)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	return wish, err
}

// audit records a wishlist change (ADR 077).
func (r *Repo) audit(ctx context.Context, actorID int64, action string, before, after *Wish) error {
	var b, a any
	id := int64(0)
	if before != nil {
		b, id = before, before.ID
	}
	if after != nil {
		a, id = after, after.ID
	}
	return audit.NewRepo(r.db).Record(ctx, actorID, "wishlist_item", id, action, b, a, "")
}

func (r *Repo) listByCharacter(ctx context.Context, charID int64) ([]Wish, error) {
	rows := []Wish{}
	if err := r.db.NewSelect().
		Model(&rows).
		Where("character_id = ?", charID).
		OrderExpr("priority DESC, id ASC").
		Scan(ctx); err != nil {
		return nil, err
	}
	return rows, nil
}

func (r *Repo) add(ctx context.Context, wish *Wish) error {
	if wish.ItemID == "" || strings.TrimSpace(wish.ItemName) == "" {
		return ErrInvalid
	}
	if wish.CharacterID <= 0 || wish.PlayerID <= 0 {
		return ErrInvalid
	}
	now := time.Now().UTC()
	if wish.CreatedAt.IsZero() {
		wish.CreatedAt = now
	}
	wish.UpdatedAt = now
	if _, err := r.db.NewInsert().Model(wish).Exec(ctx); err != nil {
		if isUniqueViolation(err) {
			return ErrConflict
		}
		return err
	}
	return nil
}

func (r *Repo) update(ctx context.Context, charID int64, itemID string, priority int, notes string, choice RollChoice) (*Wish, error) {
	res, err := r.db.NewUpdate().
		Model((*Wish)(nil)).
		Set("priority = ?", priority).
		Set("notes = ?", notes).
		Set("spec = ?", choice.Spec).
		Set("is_enhanced = ?", choice.IsEnhanced).
		Set("updated_at = ?", time.Now().UTC()).
		Where("character_id = ? AND item_id = ?", charID, itemID).
		Exec(ctx)
	if err != nil {
		return nil, err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return nil, ErrNotFound
	}
	wish := &Wish{}
	if err := r.db.NewSelect().Model(wish).Where("character_id = ? AND item_id = ?", charID, itemID).Scan(ctx); err != nil {
		return nil, err
	}
	return wish, nil
}

func (r *Repo) remove(ctx context.Context, charID int64, itemID string) error {
	if charID <= 0 || itemID == "" {
		return ErrInvalid
	}
	res, err := r.db.NewDelete().
		Model((*Wish)(nil)).
		Where("character_id = ? AND item_id = ?", charID, itemID).
		Exec(ctx)
	if err != nil {
		return err
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return ErrNotFound
	}
	return nil
}

// RaidWishlistInterest is a character interested in an item for a given raid.
type RaidWishlistInterest struct {
	CharacterID   int64  `bun:"character_id"`
	CharacterName string `bun:"character_name"`
	PlayerID      int64  `bun:"player_id"`
	PlayerName    string `bun:"player_name"`
	ItemID        string `bun:"item_id"`
}

// BulkByItemForRaid returns the roster characters of a raid that wish for one
// item (FR-19.4).
func (r *Repo) BulkByItemForRaid(ctx context.Context, raidID int64, itemID string) ([]RaidWishlistInterest, error) {
	if raidID <= 0 || itemID == "" {
		return []RaidWishlistInterest{}, nil
	}
	rows := []RaidWishlistInterest{}
	err := r.db.NewSelect().
		TableExpr("character_wishlist cw").
		Column("cw.character_id", "cw.item_id").
		ColumnExpr("COALESCE(a.character_name, c.name) AS character_name").
		Column("cw.player_id").
		ColumnExpr("COALESCE(p.name, p.username) AS player_name").
		Join("JOIN characters c ON c.id = cw.character_id").
		Join("JOIN players p ON p.id = cw.player_id").
		Join("JOIN raid_attendance a ON a.raid_id = ? AND a.character_id = cw.character_id", raidID).
		Where("cw.item_id = ?", itemID).
		Order("character_name ASC").
		Scan(ctx, &rows)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return []RaidWishlistInterest{}, nil
		}
		return nil, err
	}
	return rows, nil
}

// BulkByItemsForRaid returns all wishes of a raid's roster characters, ordered
// by item (FR-19.4).
func (r *Repo) BulkByItemsForRaid(ctx context.Context, raidID int64) ([]RaidWishlistInterest, error) {
	if raidID <= 0 {
		return []RaidWishlistInterest{}, nil
	}
	rows := []RaidWishlistInterest{}
	err := r.db.NewSelect().
		TableExpr("character_wishlist cw").
		Column("cw.character_id", "cw.item_id").
		ColumnExpr("COALESCE(a.character_name, c.name) AS character_name").
		Column("cw.player_id").
		ColumnExpr("COALESCE(p.name, p.username) AS player_name").
		Join("JOIN characters c ON c.id = cw.character_id").
		Join("JOIN players p ON p.id = cw.player_id").
		Join("JOIN raid_attendance a ON a.raid_id = ? AND a.character_id = cw.character_id", raidID).
		OrderExpr("cw.item_id ASC, character_name ASC").
		Scan(ctx, &rows)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return []RaidWishlistInterest{}, nil
		}
		return nil, err
	}
	return rows, nil
}

func isUniqueViolation(err error) bool {
	if err == nil {
		return false
	}
	s := err.Error()
	return strings.Contains(strings.ToLower(s), "unique")
}
