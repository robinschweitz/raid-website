package raidpermission

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/uptrace/bun"
	"raid-website/internal/audit"
	"raid-website/internal/validation"
)

var ErrForbidden = errors.New("raid permission denied")
var ErrInvalid = errors.New("invalid raid permission")

type Repo struct{ DB *bun.DB }

func (r Repo) RaidSeries(ctx context.Context, raid int64) (int64, error) {
	var id int64
	err := r.DB.QueryRowContext(ctx, "SELECT COALESCE(series_id,0) FROM raids WHERE id=?", raid).Scan(&id)
	return id, err
}

type Staff struct {
	ID   int64           `json:"id"`
	Name string          `json:"name"`
	Role validation.Role `json:"role"`
}

type PolicyRow struct {
	Staff  `bun:",embed"`
	Policy `bun:",embed"`
}

// Policies includes staff who still use the unrestricted role default.
func (r Repo) Policies(ctx context.Context) ([]PolicyRow, error) {
	rows := []PolicyRow{}
	err := r.DB.NewSelect().TableExpr("players AS p").
		ColumnExpr("p.id, p.name, p.role, COALESCE(policy.allowed, ?) AS allowed, COALESCE(policy.assigned_only, FALSE) AS assigned_only", All).
		Join("LEFT JOIN raid_permission_policies AS policy ON policy.player_id = p.id").
		Where("p.active = 1 AND p.role IN ('RAIDASSISTENT', 'RAIDLEADER')").OrderExpr("p.name, p.id").Scan(ctx, &rows)
	return rows, err
}

func (r Repo) Team(ctx context.Context) ([]Staff, error) {
	out := []Staff{}
	err := r.DB.NewSelect().Table("players").Column("id", "name", "role").Where("active = 1 AND role IN ('RAIDASSISTENT','RAIDLEADER')").Order("name ASC", "id ASC").Scan(ctx, &out)
	return out, err
}

func policy(ctx context.Context, db bun.IDB, id int64) (*Policy, error) {
	var p Policy
	err := db.QueryRowContext(ctx, "SELECT allowed, assigned_only FROM raid_permission_policies WHERE player_id=?", id).Scan(&p.Allowed, &p.AssignedOnly)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	return &p, err
}
func (r Repo) Policy(ctx context.Context, id int64) (*Policy, error) { return policy(ctx, r.DB, id) }
func staff(ctx context.Context, db bun.IDB, id int64) (validation.Role, error) {
	var role validation.Role
	err := db.QueryRowContext(ctx, "SELECT role FROM players WHERE id=? AND active=1", id).Scan(&role)
	return role, err
}
func leader(ctx context.Context, db bun.IDB, id, raid int64) (bool, error) {
	var yes bool
	err := db.QueryRowContext(ctx, "SELECT raid_leader_id=? OR EXISTS(SELECT 1 FROM raid_leaders WHERE raid_id=raids.id AND player_id=?) FROM raids WHERE id=?", id, id, raid).Scan(&yes)
	return yes, err
}
func (r Repo) SeriesLeader(ctx context.Context, id, series int64) (bool, error) {
	var yes bool
	err := r.DB.QueryRowContext(ctx, "SELECT raid_leader_id=? OR EXISTS(SELECT 1 FROM raid_series_leaders WHERE series_id=raid_series.id AND player_id=?) FROM raid_series WHERE id=?", id, id, series).Scan(&yes)
	return yes, err
}
func (r Repo) HasAssignedPolicies(ctx context.Context) (bool, error) {
	var yes bool
	err := r.DB.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM raid_permission_policies WHERE assigned_only=1) OR EXISTS(SELECT 1 FROM series_permission_rules)").Scan(&yes)
	return yes, err
}
func (r Repo) UnclaimedRaid(ctx context.Context, id int64) (int64, error) {
	var raid int64
	err := r.DB.QueryRowContext(ctx, "SELECT raid_id FROM unclaimed_loot WHERE id=?", id).Scan(&raid)
	return raid, err
}
func (r Repo) Effective(ctx context.Context, id, raid int64, role validation.Role) (Effective, error) {
	return EffectiveOn(ctx, r.DB, id, raid, role)
}

// EffectiveOn resolves the same policy, occurrence leader/substitute and series
// exceptions as Repo.Effective, using the supplied transaction when necessary.
// Replacement decisions must not bypass series allow/deny rules.
func EffectiveOn(ctx context.Context, db bun.IDB, id, raid int64, role validation.Role) (Effective, error) {
	base, err := occurrenceBaseOn(ctx, db, id, raid, role)
	if err != nil || !eligible(role) {
		return base, err
	}
	rule, err := occurrenceRule(ctx, db, id, raid)
	return rule.apply(base), err
}

func (r Repo) occurrenceBase(ctx context.Context, id, raid int64, role validation.Role) (Effective, error) {
	return occurrenceBaseOn(ctx, r.DB, id, raid, role)
}

func occurrenceBaseOn(ctx context.Context, db bun.IDB, id, raid int64, role validation.Role) (Effective, error) {
	if role == validation.RoleAdmin || !role.AtLeast(validation.RoleRaidassistent) {
		return Base(role, nil, false), nil
	}
	p, err := policy(ctx, db, id)
	if err != nil {
		return Effective{}, err
	}
	if p == nil || !p.AssignedOnly {
		return Base(role, p, false), nil
	}
	own, err := leader(ctx, db, id, raid)
	if err != nil {
		return Effective{}, err
	}
	base := Base(role, p, own)
	if own {
		return base, nil
	}
	var from int64
	var actions Actions
	err = db.QueryRowContext(ctx, "SELECT grantor_id,allowed FROM raid_substitutes WHERE player_id=? AND raid_id=?", id, raid).Scan(&from, &actions)
	if errors.Is(err, sql.ErrNoRows) {
		return base, nil
	}
	if err != nil {
		return Effective{}, err
	}
	authority, err := grantor(ctx, db, from, raid)
	if err != nil {
		return Effective{}, err
	}
	return Effective{Allowed: p.Allowed & actions & authority, Source: "substitute"}, nil
}

func grantor(ctx context.Context, db bun.IDB, id, raid int64) (Actions, error) {
	role, err := staff(ctx, db, id)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, nil
	}
	if err != nil {
		return 0, err
	}
	if role == validation.RoleAdmin {
		return All, nil
	}
	if role != validation.RoleRaidleader {
		return 0, nil
	}
	own, err := leader(ctx, db, id, raid)
	if err != nil || !own {
		return 0, err
	}
	p, err := policy(ctx, db, id)
	if err != nil {
		return 0, err
	}
	rule, err := occurrenceRule(ctx, db, id, raid)
	return rule.apply(Base(role, p, true)).Allowed, err
}
func eligible(role validation.Role) bool {
	return role == validation.RoleRaidassistent || role == validation.RoleRaidleader
}
func record(ctx context.Context, tx bun.Tx, actor int64, key, action string, before, after any) error {
	b, err := json.Marshal(before)
	if err != nil {
		return err
	}
	a, err := json.Marshal(after)
	if err != nil {
		return err
	}
	_, err = tx.NewInsert().Model(&audit.Log{ActorID: &actor, EntityID: key, EntityType: "raid_permission", Action: action, BeforeJSON: string(b), AfterJSON: string(a), CreatedAt: time.Now().UTC()}).Exec(ctx)
	return err
}
func (r Repo) SetPolicy(ctx context.Context, actor, target int64, p Policy) error {
	return r.DB.RunInTx(ctx, nil, func(ctx context.Context, tx bun.Tx) error {
		role, err := staff(ctx, tx, actor)
		if err != nil {
			return err
		}
		if role != validation.RoleAdmin {
			return ErrForbidden
		}
		role, err = staff(ctx, tx, target)
		if err != nil {
			return err
		}
		if !eligible(role) || p.Allowed & ^All != 0 {
			return ErrInvalid
		}
		old, err := policy(ctx, tx, target)
		if err != nil {
			return err
		}
		_, err = tx.ExecContext(ctx, "INSERT INTO raid_permission_policies(player_id,allowed,assigned_only) VALUES (?,?,?) ON CONFLICT(player_id) DO UPDATE SET allowed=excluded.allowed,assigned_only=excluded.assigned_only", target, p.Allowed, p.AssignedOnly)
		if err != nil {
			return err
		}
		return record(ctx, tx, actor, fmt.Sprint(target), "set_policy", old, p)
	})
}

type Grant struct {
	PlayerID  int64   `json:"player_id"`
	GrantorID int64   `json:"grantor_id"`
	Allowed   Actions `json:"allowed"`
}

type SeriesRule struct {
	Allow Actions `json:"allow"`
	Deny  Actions `json:"deny"`
}

func (s SeriesRule) apply(e Effective) Effective {
	if s.Allow|s.Deny != 0 {
		e.Allowed = (e.Allowed | s.Allow) &^ s.Deny
		e.Source = "series"
	}
	return e
}

func readRule(ctx context.Context, db bun.IDB, query string, args ...any) (SeriesRule, error) {
	var rule SeriesRule
	err := db.QueryRowContext(ctx, query, args...).Scan(&rule.Allow, &rule.Deny)
	if errors.Is(err, sql.ErrNoRows) {
		return rule, nil
	}
	return rule, err
}
func occurrenceRule(ctx context.Context, db bun.IDB, id, raid int64) (SeriesRule, error) {
	return readRule(ctx, db, "SELECT allow_mask,deny_mask FROM series_permission_rules WHERE player_id=? AND series_id=(SELECT series_id FROM raids WHERE id=?)", id, raid)
}
func seriesRule(ctx context.Context, db bun.IDB, id, series int64) (SeriesRule, error) {
	return readRule(ctx, db, "SELECT allow_mask,deny_mask FROM series_permission_rules WHERE player_id=? AND series_id=?", id, series)
}

func (r Repo) SeriesEffective(ctx context.Context, id, series int64, role validation.Role) (Effective, error) {
	p, err := r.Policy(ctx, id)
	if err != nil {
		return Effective{}, err
	}
	own := false
	if p != nil && p.AssignedOnly && series > 0 {
		own, err = r.SeriesLeader(ctx, id, series)
		if err != nil {
			return Effective{}, err
		}
	}
	base := Base(role, p, own)
	if series <= 0 || !eligible(role) {
		return base, nil
	}
	rule, err := seriesRule(ctx, r.DB, id, series)
	return rule.apply(base), err
}

func (r Repo) SeriesHasRules(ctx context.Context, series int64) (bool, error) {
	var yes bool
	err := r.DB.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM series_permission_rules WHERE series_id=?)", series).Scan(&yes)
	return yes, err
}

type SeriesRow struct {
	Staff     `bun:",embed"`
	Allow     Actions `json:"allow"`
	Deny      Actions `json:"deny"`
	Inherited Actions `json:"inherited"`
}

func (r Repo) SeriesRows(ctx context.Context, series int64) ([]SeriesRow, error) {
	var exists int
	if err := r.DB.QueryRowContext(ctx, "SELECT 1 FROM raid_series WHERE id=?", series).Scan(&exists); err != nil {
		return nil, err
	}
	rows := []SeriesRow{}
	err := r.DB.NewSelect().TableExpr("players AS p").ColumnExpr(`p.id,p.name,p.role,COALESCE(s.allow_mask,0) AS allow,COALESCE(s.deny_mask,0) AS deny, CASE WHEN a.assigned_only=1 AND NOT EXISTS (SELECT 1 FROM raid_series r WHERE r.id=? AND r.raid_leader_id=p.id) AND NOT EXISTS (SELECT 1 FROM raid_series_leaders l WHERE l.series_id=? AND l.player_id=p.id) THEN 0 ELSE COALESCE(a.allowed,?) END AS inherited`, series, series, All).Join("LEFT JOIN raid_permission_policies a ON a.player_id=p.id").Join("LEFT JOIN series_permission_rules s ON s.player_id=p.id AND s.series_id=?", series).Where("p.active=1 AND p.role IN ('RAIDASSISTENT','RAIDLEADER')").OrderExpr("p.name,p.id").Scan(ctx, &rows)
	return rows, err
}

func (r Repo) SetSeriesRule(ctx context.Context, actor, target, series int64, rule SeriesRule) error {
	return r.DB.RunInTx(ctx, nil, func(ctx context.Context, tx bun.Tx) error {
		role, err := staff(ctx, tx, actor)
		if err != nil {
			return err
		}
		if role != validation.RoleAdmin {
			return ErrForbidden
		}
		role, err = staff(ctx, tx, target)
		if err != nil {
			return err
		}
		if !eligible(role) || (rule.Allow|rule.Deny)&^All != 0 || rule.Allow&rule.Deny != 0 {
			return ErrInvalid
		}
		var exists int
		if err := tx.QueryRowContext(ctx, "SELECT 1 FROM raid_series WHERE id=?", series).Scan(&exists); err != nil {
			return err
		}
		old, err := seriesRule(ctx, tx, target, series)
		if err != nil || old == rule {
			return err
		}
		if rule == (SeriesRule{}) {
			_, err = tx.ExecContext(ctx, "DELETE FROM series_permission_rules WHERE player_id=? AND series_id=?", target, series)
		} else {
			_, err = tx.ExecContext(ctx, "INSERT INTO series_permission_rules(series_id,player_id,allow_mask,deny_mask) VALUES(?,?,?,?) ON CONFLICT(series_id,player_id) DO UPDATE SET allow_mask=excluded.allow_mask, deny_mask=excluded.deny_mask", series, target, rule.Allow, rule.Deny)
		}
		if err != nil {
			return err
		}
		return record(ctx, tx, actor, fmt.Sprintf("series:%d/player:%d", series, target), "set_series_rule", old, rule)
	})
}

func (r Repo) Delegable(ctx context.Context, id, raid int64) (Actions, error) {
	return grantor(ctx, r.DB, id, raid)
}
func (r Repo) Grants(ctx context.Context, raid int64) ([]Grant, error) {
	list := []Grant{}
	err := r.DB.NewSelect().Table("raid_substitutes").Column("player_id", "grantor_id", "allowed").Where("raid_id=?", raid).Order("player_id").Scan(ctx, &list)
	return list, err
}
func (r Repo) SetGrant(ctx context.Context, actor, target, raid int64, actions Actions) error {
	return r.DB.RunInTx(ctx, nil, func(ctx context.Context, tx bun.Tx) error {
		if actor == target {
			return ErrInvalid
		}
		var exists int
		if err := tx.QueryRowContext(ctx, "SELECT 1 FROM raids WHERE id=?", raid).Scan(&exists); err != nil {
			return err
		}
		role, err := staff(ctx, tx, actor)
		if err != nil {
			return err
		}
		authority, err := grantor(ctx, tx, actor, raid)
		if err != nil {
			return err
		}
		if authority == 0 || actions & ^authority != 0 {
			return ErrForbidden
		}
		var old Grant
		err = tx.QueryRowContext(ctx, "SELECT player_id,grantor_id,allowed FROM raid_substitutes WHERE raid_id=? AND player_id=?", raid, target).Scan(&old.PlayerID, &old.GrantorID, &old.Allowed)
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			return err
		}
		if old.GrantorID != 0 && old.GrantorID != actor && role != validation.RoleAdmin {
			return ErrForbidden
		}
		if actions == 0 {
			_, err = tx.ExecContext(ctx, "DELETE FROM raid_substitutes WHERE raid_id=? AND player_id=?", raid, target)
		} else {
			recipient, e := staff(ctx, tx, target)
			if e != nil {
				return e
			}
			if !eligible(recipient) {
				return ErrInvalid
			}
			_, err = tx.ExecContext(ctx, "INSERT INTO raid_substitutes(raid_id,player_id,grantor_id,allowed) VALUES (?,?,?,?) ON CONFLICT(raid_id,player_id) DO UPDATE SET grantor_id=excluded.grantor_id,allowed=excluded.allowed", raid, target, actor, actions)
		}
		if err != nil {
			return err
		}
		return record(ctx, tx, actor, fmt.Sprintf("%d/%d", raid, target), "set_substitute", old, Grant{target, actor, actions})
	})
}
