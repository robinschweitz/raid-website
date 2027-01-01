package character

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"raid-website/internal/attendance"
	"raid-website/internal/audit"
	"raid-website/internal/player"
	"raid-website/internal/validation"
)

var (
	ErrNotFound           = errors.New("character not found")
	ErrInvalidActor       = errors.New("actor does not exist")
	ErrForbidden          = errors.New("character correction requires admin")
	ErrReasonRequired     = errors.New("reason is required")
	ErrInvalidName        = errors.New("name cannot be empty")
	ErrInvalidClass       = errors.New("unknown class")
	ErrInvalidSpec        = errors.New("spec does not belong to the class")
	ErrInvalidGearScore   = errors.New("gear score out of range")
	ErrPlayerNotFound     = errors.New("target player not found")
	ErrSameOwner          = errors.New("character already belongs to this player")
	ErrAttendanceConflict = errors.New("target player already has this character in a raid roster")
)

// Patch contains only fields that a character correction may change.
type Patch struct {
	Name       *string `json:"name"`
	Class      *string `json:"class"`
	MainSpec   *string `json:"main_spec"`
	SecondSpec *string `json:"second_spec"`
	IsMain     *bool   `json:"is_main"`
	Active     *bool   `json:"active"`
	Reason     string  `json:"reason"`
}

// Service applies audited character corrections.
type Service struct {
	repo *Repo
}

type ownerSnapshot struct {
	*Character
	OwnerName string `json:"owner_name"`
}

type attendanceOwnerSnapshot struct {
	*attendance.Attendance
	OwnerName string `json:"owner_name"`
}

// NewService constructs a correction service using the existing repository.
func NewService(repo *Repo) *Service {
	return &Service{repo: repo}
}

// Correct applies a partial update and records its history atomically.
func (s *Service) Correct(ctx context.Context, actorID, characterID int64, patch Patch) (*Character, error) {
	patch.Reason = strings.TrimSpace(patch.Reason)
	if patch.Name != nil && *patch.Name == "" {
		return nil, ErrInvalidName
	}
	if patch.Class != nil {
		class := validation.NormalizeClassName(*patch.Class)
		if _, ok := validation.ClassSpecs[class]; !ok {
			return nil, ErrInvalidClass
		}
		patch.Class = &class
	}
	var corrected *Character
	err := s.repo.correctInTransaction(ctx, func(chars *Repo, players *player.Repo, _ *attendance.Repo, audits *audit.Repo) error {
		actor, err := players.Get(ctx, actorID)
		if errors.Is(err, sql.ErrNoRows) {
			return ErrInvalidActor
		}
		if err != nil {
			return fmt.Errorf("load correction actor: %w", err)
		}
		if !actor.Role.AtLeast(validation.RoleAdmin) {
			return ErrForbidden
		}
		c, err := chars.Get(ctx, characterID)
		if errors.Is(err, sql.ErrNoRows) {
			return ErrNotFound
		}
		if err != nil {
			return fmt.Errorf("load character for correction: %w", err)
		}
		before, err := json.Marshal(c)
		if err != nil {
			return fmt.Errorf("encode character before correction: %w", err)
		}
		oldName := c.Name
		if patch.Name != nil {
			c.Name = *patch.Name
		}
		if patch.Class != nil {
			c.Class = *patch.Class
		}
		if patch.MainSpec != nil {
			c.MainSpec = *patch.MainSpec
		}
		if patch.SecondSpec != nil {
			c.SecondSpec = *patch.SecondSpec
		}
		if patch.IsMain != nil {
			c.IsMain = *patch.IsMain
		}
		if patch.Active != nil {
			c.Active = *patch.Active
		}
		now := time.Now().UTC()
		c.UpdatedAt = now
		action := "update"
		if c.Name != oldName {
			c.NameChangedAt = &now
			action = "rename"
		}
		after, err := json.Marshal(c)
		if err != nil {
			return fmt.Errorf("encode character after correction: %w", err)
		}
		if err := chars.Update(ctx, c); err != nil {
			return fmt.Errorf("update corrected character: %w", err)
		}
		if c.Name != oldName {
			if err := chars.InsertNameHistory(ctx, &NameHistory{CharacterID: c.ID, OldName: oldName, NewName: c.Name, ActorID: actorID, Reason: patch.Reason, CreatedAt: now}); err != nil {
				return fmt.Errorf("record character name history: %w", err)
			}
		}
		if err := audits.Insert(ctx, &audit.Log{ActorID: &actorID, EntityType: "character", EntityID: strconv.FormatInt(c.ID, 10), Action: action, BeforeJSON: string(before), AfterJSON: string(after), Reason: patch.Reason, CreatedAt: now}); err != nil {
			return fmt.Errorf("audit character correction: %w", err)
		}
		corrected = c
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("correct character %d: %w", characterID, err)
	}
	return corrected, nil
}

// MaxGearScore is the highest gear score an owner may set by hand (FR-6.17).
const MaxGearScore = 10000

// SetOwnSpecs lets the owner (MEMBER and higher) choose main and second spec of
// an own character (FR-6.16) and, when gearScore is given, its gear score
// (FR-6.17). Later profile reloads keep the specs; a differing gear score is asked about.
func (s *Service) SetOwnSpecs(ctx context.Context, actorID, characterID int64, mainSpec, secondSpec string, gearScore *int) (*Character, error) {
	if gearScore != nil && (*gearScore < 0 || *gearScore > MaxGearScore) {
		return nil, ErrInvalidGearScore
	}
	mainSpec = strings.TrimSpace(mainSpec)
	secondSpec = strings.TrimSpace(secondSpec)
	var updated *Character
	err := s.repo.correctInTransaction(ctx, func(chars *Repo, players *player.Repo, _ *attendance.Repo, audits *audit.Repo) error {
		actor, err := players.Get(ctx, actorID)
		if errors.Is(err, sql.ErrNoRows) {
			return ErrInvalidActor
		}
		if err != nil {
			return fmt.Errorf("load spec actor: %w", err)
		}
		c, err := chars.Get(ctx, characterID)
		if errors.Is(err, sql.ErrNoRows) {
			return ErrNotFound
		}
		if err != nil {
			return fmt.Errorf("load character for specs: %w", err)
		}
		if !actor.Active || !actor.Role.AtLeast(validation.RoleMember) || c.PlayerID != actorID {
			return ErrForbidden
		}
		classSpecs := validation.ClassSpecs[validation.NormalizeClassName(c.Class)]
		if !slices.Contains(classSpecs, mainSpec) || (secondSpec != "" && (secondSpec == mainSpec || !slices.Contains(classSpecs, secondSpec))) {
			return ErrInvalidSpec
		}
		before, err := json.Marshal(c)
		if err != nil {
			return fmt.Errorf("encode character before spec change: %w", err)
		}
		now := time.Now().UTC()
		c.MainSpec = mainSpec
		c.SecondSpec = secondSpec
		c.SpecsChosenAt = &now
		if gearScore != nil {
			c.GearScore = gearScore
			c.GearScoreChosenAt = &now
		}
		c.UpdatedAt = now
		after, err := json.Marshal(c)
		if err != nil {
			return fmt.Errorf("encode character after spec change: %w", err)
		}
		if err := chars.Update(ctx, c); err != nil {
			return fmt.Errorf("update character specs: %w", err)
		}
		if err := audits.Insert(ctx, &audit.Log{ActorID: &actorID, EntityType: "character", EntityID: strconv.FormatInt(c.ID, 10), Action: "set_own_specs", BeforeJSON: string(before), AfterJSON: string(after), CreatedAt: now}); err != nil {
			return fmt.Errorf("audit character specs: %w", err)
		}
		updated = c
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("set specs of character %d: %w", characterID, err)
	}
	return updated, nil
}

// Transfer moves a character to another player, correcting all matching roster
// rows. Wishlist ownership follows it; loot and Enhance Points remain intact.
func (s *Service) Transfer(ctx context.Context, actorID, characterID, targetPlayerID int64) (*Character, error) {
	if targetPlayerID <= 0 {
		return nil, ErrPlayerNotFound
	}
	var transferred *Character
	err := s.repo.correctInTransaction(ctx, func(chars *Repo, players *player.Repo, attendances *attendance.Repo, audits *audit.Repo) error {
		actor, err := players.Get(ctx, actorID)
		if errors.Is(err, sql.ErrNoRows) {
			return ErrInvalidActor
		}
		if err != nil {
			return fmt.Errorf("load transfer actor: %w", err)
		}
		if !actor.Role.AtLeast(validation.RoleAdmin) {
			return ErrForbidden
		}
		c, err := chars.Get(ctx, characterID)
		if errors.Is(err, sql.ErrNoRows) {
			return ErrNotFound
		}
		if err != nil {
			return fmt.Errorf("load character for transfer: %w", err)
		}
		if c.PlayerID == targetPlayerID {
			return ErrSameOwner
		}
		source, err := players.Get(ctx, c.PlayerID)
		if err != nil {
			return fmt.Errorf("load current character owner: %w", err)
		}
		target, err := players.Get(ctx, targetPlayerID)
		if errors.Is(err, sql.ErrNoRows) {
			return ErrPlayerNotFound
		}
		if err != nil {
			return fmt.Errorf("load target character owner: %w", err)
		}

		now := time.Now().UTC()
		before := ownerSnapshot{Character: c, OwnerName: source.Name}
		updated := *c
		updated.PlayerID = target.ID
		updated.UpdatedAt = now
		after := ownerSnapshot{Character: &updated, OwnerName: target.Name}
		if err := chars.Update(ctx, &updated); err != nil {
			return fmt.Errorf("update character owner: %w", err)
		}
		if err := chars.UpdateWishlistOwner(ctx, updated.ID, target.ID, now); err != nil {
			return fmt.Errorf("update wishlist owner: %w", err)
		}
		if err := chars.MoveReplacementReferences(ctx, updated.ID, target.ID); err != nil {
			return fmt.Errorf("update replacement request ownership: %w", err)
		}
		rows, err := attendances.ListByCharacter(ctx, updated.ID)
		if err != nil {
			return fmt.Errorf("list character attendance: %w", err)
		}
		for _, row := range rows {
			conflicts, err := attendances.Exists(ctx, row.RaidID, target.ID, updated.ID)
			if err != nil {
				return fmt.Errorf("check roster transfer conflict: %w", err)
			}
			if conflicts {
				return ErrAttendanceConflict
			}
		}
		for _, row := range rows {
			beforeAttendance := row
			beforeAttendanceSnapshot := attendanceOwnerSnapshot{Attendance: &beforeAttendance, OwnerName: source.Name}
			row.PlayerID = target.ID
			row.UpdatedAt = now
			if err := attendances.Update(ctx, &row); err != nil {
				return fmt.Errorf("update attendance owner: %w", err)
			}
			afterAttendanceSnapshot := attendanceOwnerSnapshot{Attendance: &row, OwnerName: target.Name}
			if err := audits.Record(ctx, actorID, "attendance", row.ID, "character_owner_transfer", beforeAttendanceSnapshot, afterAttendanceSnapshot, ""); err != nil {
				return fmt.Errorf("audit attendance transfer: %w", err)
			}
		}
		if err := audits.Record(ctx, actorID, "character", updated.ID, "transfer_owner", before, after, ""); err != nil {
			return fmt.Errorf("audit character transfer: %w", err)
		}
		transferred = &updated
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("transfer character %d: %w", characterID, err)
	}
	return transferred, nil
}
