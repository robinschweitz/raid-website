package replacement

import (
	"context"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/uptrace/bun"

	"raid-website/internal/attendance"
	"raid-website/internal/raid"
	"raid-website/internal/raidsignup"
	"raid-website/internal/validation"
)

// History summarizes a player's appearances in the most comparable completed raids.
type History struct {
	Appearances int
	LastPlayedAt *time.Time
}

type candidateProfile struct {
	PlayerID int64 `bun:"player_id"`
	PlayerName string `bun:"player_name"`
	PlayerRole validation.Role `bun:"player_role"`
	PlayerActive bool `bun:"player_active"`
	Username *string `bun:"username"`
	CharacterID int64 `bun:"character_id"`
	CharacterName string `bun:"character_name"`
	Class string `bun:"class"`
	MainSpec string `bun:"main_spec"`
	SecondSpec string `bun:"second_spec"`
	GearScore *int `bun:"gear_score"`
	CharacterActive bool `bun:"character_active"`
}

type historyRow struct {
	PlayerID int64 `bun:"player_id"`
	Appearances int `bun:"appearances"`
	LastPlayedAt *time.Time `bun:"last_played_at"`
}

// comparableRaidIDs prefers the same series, then the same catalog instance,
// and finally the latest completed raids when neither has useful history.
func (s *RequestService) comparableRaidIDs(ctx context.Context, current *raid.Raid) ([]int64, error) {
	query := func(seriesID *int64, instanceID *string) ([]int64, error) {
		ids := make([]int64, 0, 10)
		q := s.db.NewSelect().TableExpr("raids AS r").Column("r.id").
			Where("r.id <> ?", current.ID).
			Where("r.status = 'COMPLETED'").
			Where("r.completed_at IS NOT NULL")
		if seriesID != nil {
			q = q.Where("r.series_id = ?", *seriesID)
		} else if instanceID != nil && *instanceID != "" {
			q = q.Where("r.catalog_instance_id = ?", *instanceID)
		}
		err := q.OrderExpr("r.completed_at DESC, r.id DESC").Limit(10).Scan(ctx, &ids)
		return ids, err
	}

	// Prefer the same series. If it has no completed comparison raids, fall
	// back to the same catalog instance; otherwise use the latest ten raids.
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

// historyForRaid counts actual non-bench appearances, not signups or invitations.
// Lower counts and older last-played dates are preferred for substitute fairness.
func (s *RequestService) historyForRaid(ctx context.Context, current *raid.Raid) (map[int64]History, error) {
	ids, err := s.comparableRaidIDs(ctx, current)
	if err != nil {
		return nil, err
	}
	out := make(map[int64]History)
	if len(ids) == 0 {
		return out, nil
	}
	rows := make([]historyRow, 0)
	err = s.db.NewSelect().TableExpr("raid_attendance AS a").
		ColumnExpr("a.player_id, COUNT(DISTINCT a.raid_id) AS appearances, MAX(r.completed_at) AS last_played_at").
		Join("JOIN raids AS r ON r.id = a.raid_id").
		Where("a.raid_id IN (?)", bun.In(ids)).
		Where("a.is_bench = FALSE").
		Group("a.player_id").
		Scan(ctx, &rows)
	if err != nil {
		return nil, err
	}
	for _, row := range rows {
		out[row.PlayerID] = History{Appearances: row.Appearances, LastPlayedAt: row.LastPlayedAt}
	}
	return out, nil
}

// activeProfiles is the active character directory used for manual search and
// for enriching candidates discovered from bench/signups with account metadata.
func activeProfiles(ctx context.Context, db bun.IDB) ([]candidateProfile, error) {
	rows := make([]candidateProfile, 0)
	err := db.NewSelect().TableExpr("characters AS c").
		ColumnExpr("p.id AS player_id, p.name AS player_name, p.role AS player_role, p.active AS player_active, p.username AS username, c.id AS character_id, c.name AS character_name, c.class AS class, c.main_spec AS main_spec, c.second_spec AS second_spec, c.gear_score AS gear_score, c.active AS character_active").
		Join("JOIN players AS p ON p.id = c.player_id").
		Where("p.active = TRUE").
		Where("c.active = TRUE").
		OrderExpr("c.name COLLATE NOCASE ASC, c.id ASC").
		Scan(ctx, &rows)
	return rows, err
}

// candidateStage preserves the requested fit tiers: exact class/spec first,
// another spec of the requested class second, and role-compatible alternatives third.
func candidateStage(v Vacancy, className, spec string) (int, int, []string) {
	stage, score := 3, 60
	reasons := []string{"Rolle passt zur gesuchten Position"}
	className = validation.NormalizeClassName(className)
	if v.Class != "" && className == v.Class {
		stage, score = 2, 80
		reasons = append(reasons, "Klasse passt zur gewünschten Klasse")
	}
	if v.Spec != "" && className == v.Class && spec == v.Spec {
		stage, score = 1, 100
		reasons = append(reasons, "Spezialisierung passt exakt")
	}
	return stage, score, reasons
}

func declinedPlayers(absences []raidsignup.Absence) map[int64]bool {
	out := make(map[int64]bool)
	for _, absence := range absences {
		if absence.Status == raidsignup.AbsenceDeclined {
			out[absence.PlayerID] = true
		}
	}
	return out
}

func tentativePlayers(absences []raidsignup.Absence) map[int64]bool {
	out := make(map[int64]bool)
	for _, absence := range absences {
		if absence.Status == raidsignup.AbsenceTentative {
			out[absence.PlayerID] = true
		}
	}
	return out
}

// currentEffects excludes the selected seat and the bench. Only effects potentially
// supplied by the remaining active roster count as already covered.
func currentEffects(roster []attendance.Attendance, targetID int64) (map[string]string, map[string]string) {
	buffs := make(map[string]string)
	debuffs := make(map[string]string)
	for _, row := range roster {
		if row.IsBench || row.ID == targetID {
			continue
		}
		set := effectsForSpec(row.Class, row.Spec)
		for key, label := range set.buffs {
			buffs[key] = label
		}
		for key, label := range set.debuffs {
			debuffs[key] = label
		}
	}
	return buffs, debuffs
}

// EnrichCandidates applies login eligibility, guest labels, WotLK effect coverage,
// comparable-raid fairness and optional manual directory search to the pure
// stage-matched search result.
func (s *RequestService) EnrichCandidates(
	ctx context.Context,
	current *raid.Raid,
	vacancy Vacancy,
	roster []attendance.Attendance,
	absences []raidsignup.Absence,
	candidates []Candidate,
	targetAttendanceID int64,
	includeDirectory bool,
	query string,
) ([]Candidate, error) {
	if current == nil {
		return nil, ErrRequestRaidState
	}
	if includeDirectory && len(strings.TrimSpace(query)) < 2 {
		return nil, ErrRequestInvalid
	}
	profiles, err := activeProfiles(ctx, s.db)
	if err != nil {
		return nil, err
	}
	byCharacter := make(map[int64]candidateProfile, len(profiles))
	for _, p := range profiles {
		byCharacter[p.CharacterID] = p
	}
	history, err := s.historyForRaid(ctx, current)
	if err != nil {
		return nil, err
	}
	coveredBuffs, coveredDebuffs := currentEffects(roster, targetAttendanceID)
	declined := declinedPlayers(absences)
	tentative := tentativePlayers(absences)
	rostered := make(map[int64]bool)
	for _, row := range roster {
		if !row.IsBench {
			// The player being replaced must not reappear as an open signup candidate.
			rostered[row.PlayerID] = true
		}
	}
	seen := make(map[string]bool)
	enriched := make([]Candidate, 0, len(candidates)+len(profiles))
	addMetadata := func(candidate *Candidate, p candidateProfile) {
		candidate.PlayerID = p.PlayerID
		candidate.CharacterID = p.CharacterID
		candidate.CharacterName = p.CharacterName
		candidate.Class = validation.NormalizeClassName(p.Class)
		candidate.GearScore = p.GearScore
		candidate.IsGuest = p.PlayerRole == validation.RoleGuest
		candidate.CanRequest = p.PlayerActive && p.Username != nil && strings.TrimSpace(*p.Username) != ""
		candidate.Tentative = tentative[p.PlayerID]
		if candidate.Tentative && !contains(candidate.Warnings, "Spieler ist als unsicher gemeldet") {
			candidate.Warnings = append(candidate.Warnings, "Spieler ist als unsicher gemeldet")
		}
		if !candidate.CanRequest {
			candidate.Warnings = append(candidate.Warnings, "Kein aktives Website-Konto; nur manuelle Übernahme möglich")
		}
		h := history[p.PlayerID]
		candidate.RecentAttendanceCount = h.Appearances
		candidate.LastPlayedAt = h.LastPlayedAt
		set := effectsForSpec(candidate.Class, candidate.Spec)
		candidate.Buffs = effectLabels(set.buffs)
		candidate.Debuffs = effectLabels(set.debuffs)
		candidate.NewBuffs = effectCoverage(set.buffs, coveredBuffs)
		candidate.NewDebuffs = effectCoverage(set.debuffs, coveredDebuffs)
		added := len(candidate.NewBuffs) + len(candidate.NewDebuffs)
		candidate.CoverageScore = added
		if added > 0 {
			candidate.Reasons = append(candidate.Reasons, addedString(added))
		}
		if h.Appearances == 0 {
			candidate.Reasons = append(candidate.Reasons, "In den letzten zehn vergleichbaren Raids nicht eingesetzt")
		} else {
			candidate.Reasons = append(candidate.Reasons, "Einsätze in vergleichbaren Raids: "+intString(h.Appearances))
		}
	}

	for _, candidate := range candidates {
		if declined[candidate.PlayerID] || rostered[candidate.PlayerID] {
			continue
		}
		p, ok := byCharacter[candidate.CharacterID]
		if !ok || p.PlayerID != candidate.PlayerID {
			continue
		}
		key := strconv.FormatInt(candidate.CharacterID, 10) + ":" + candidate.Spec
		if seen[key] {
			continue
		}
		seen[key] = true
		addMetadata(&candidate, p)
		enriched = append(enriched, candidate)
	}

	if includeDirectory {
		queryLower := strings.ToLower(strings.TrimSpace(query))
		for _, p := range profiles {
			if declined[p.PlayerID] || rostered[p.PlayerID] {
				continue
			}
			if !strings.Contains(strings.ToLower(p.CharacterName), queryLower) &&
				!strings.Contains(strings.ToLower(p.PlayerName), queryLower) {
				continue
			}
			specs := []string{p.MainSpec}
			if p.SecondSpec != "" && p.SecondSpec != p.MainSpec {
				specs = append(specs, p.SecondSpec)
			}
			for _, spec := range specs {
				role, ok := RoleForSpec(p.Class, spec)
				if !ok || role != vacancy.Role {
					continue
				}
				key := strconv.FormatInt(p.CharacterID, 10) + ":" + spec
				if seen[key] {
					continue
				}
				seen[key] = true
				stage, score, reasons := candidateStage(vacancy, p.Class, spec)
				candidate := Candidate{
					PlayerID: p.PlayerID, CharacterID: p.CharacterID,
					CharacterName: p.CharacterName, Class: validation.NormalizeClassName(p.Class),
					Spec: spec, Role: role, Source: "DIRECTORY", Stage: stage, Score: score,
					Reasons: reasons, Warnings: []string{},
				}
				if declined[p.PlayerID] {
					continue
				}
				addMetadata(&candidate, p)
				if candidate.IsGuest {
					candidate.Reasons = append(candidate.Reasons, "Gastkonto im Spielerverzeichnis")
				}
				enriched = append(enriched, candidate)
			}
		}
	}
	// Keep fit stage as the primary sort. Within a stage, prefer new raid effects,
	// then fewer recent appearances, then bench/signup source and gear score.
	sort.SliceStable(enriched, func(i, j int) bool {
		a, b := enriched[i], enriched[j]
		if a.Stage != b.Stage {
			return a.Stage < b.Stage
		}
		aCoverage := len(a.NewBuffs) + len(a.NewDebuffs)
		bCoverage := len(b.NewBuffs) + len(b.NewDebuffs)
		if aCoverage != bCoverage {
			return aCoverage > bCoverage
		}
		if a.RecentAttendanceCount != b.RecentAttendanceCount {
			return a.RecentAttendanceCount < b.RecentAttendanceCount
		}
		if a.LastPlayedAt == nil && b.LastPlayedAt != nil {
			return true
		}
		if a.LastPlayedAt != nil && b.LastPlayedAt == nil {
			return false
		}
		if a.LastPlayedAt != nil && b.LastPlayedAt != nil && !a.LastPlayedAt.Equal(*b.LastPlayedAt) {
			return a.LastPlayedAt.Before(*b.LastPlayedAt)
		}
		sourceRank := func(source string) int {
			switch source {
			case "BENCH": return 0
			case "SIGNUP": return 1
			default: return 2
			}
		}
		if sourceRank(a.Source) != sourceRank(b.Source) {
			return sourceRank(a.Source) < sourceRank(b.Source)
		}
		if a.GearScore != nil && b.GearScore != nil && *a.GearScore != *b.GearScore {
			return *a.GearScore > *b.GearScore
		}
		if a.GearScore != nil && b.GearScore == nil {
			return true
		}
		if a.GearScore == nil && b.GearScore != nil {
			return false
		}
		if a.CharacterName != b.CharacterName {
			return strings.ToLower(a.CharacterName) < strings.ToLower(b.CharacterName)
		}
		if a.PlayerID != b.PlayerID {
			return a.PlayerID < b.PlayerID
		}
		if a.CharacterID != b.CharacterID {
			return a.CharacterID < b.CharacterID
		}
		return a.Spec < b.Spec
	})
	return enriched, nil
}

func contains(values []string, value string) bool {
	for _, item := range values {
		if item == value { return true }
	}
	return false
}

func intString(value int) string {
	return fmtInt(value)
}

func fmtInt(value int) string {
	if value == 0 { return "0" }
	const digits = "0123456789"
	var b [20]byte
	i := len(b)
	for value > 0 {
		i--
		b[i] = digits[value%10]
		value /= 10
	}
	return string(b[i:])
}

func addedString(count int) string {
	return intString(count) + " zusätzliche, bisher ungedeckte Raid-Effekte"
}

