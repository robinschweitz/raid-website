package replacement

import (
	"context"
	"sort"
	"strconv"
	"strings"
	"time"

	"raid-website/internal/attendance"
	"raid-website/internal/raid"
	"raid-website/internal/raidsignup"
	"raid-website/internal/validation"
)

// History summarizes a player's appearances in the most comparable completed raids.
type History struct {
	Appearances  int
	LastPlayedAt *time.Time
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
	profiles, err := activeReplacementProfiles(ctx, s.db)
	if err != nil {
		return nil, err
	}
	byCharacter := make(map[int64]candidateProfile, len(profiles))
	for _, p := range profiles {
		byCharacter[p.CharacterID] = p
	}
	history, err := replacementHistoryForRaid(ctx, s.db, current)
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
		candidate.TargetPlayerDeclined = vacancy.ExcludedPlayerID > 0 && declined[vacancy.ExcludedPlayerID]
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
			candidate.Reasons = append(candidate.Reasons, "Einsätze in vergleichbaren Raids: "+strconv.Itoa(h.Appearances))
		}
	}

	for _, candidate := range candidates {
		if declined[candidate.PlayerID] || rostered[candidate.PlayerID] || candidate.PlayerID == vacancy.ExcludedPlayerID {
			continue
		}
		p, ok := byCharacter[candidate.CharacterID]
		if !ok || p.PlayerID != candidate.PlayerID || (vacancy.MinGearScore != nil && (p.GearScore == nil || *p.GearScore < *vacancy.MinGearScore)) {
			continue
		}
		if vacancy.DamageGroup != "" {
			group, known := DamageGroupForSpec(candidate.Class, candidate.Spec)
			if !known || group != vacancy.DamageGroup {
				continue
			}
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
			if declined[p.PlayerID] || rostered[p.PlayerID] || p.PlayerID == vacancy.ExcludedPlayerID {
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
				if vacancy.MinGearScore != nil && (p.GearScore == nil || *p.GearScore < *vacancy.MinGearScore) {
					continue
				}
				role, ok := RoleForSpec(p.Class, spec)
				if !ok || role != vacancy.Role {
					continue
				}
				if vacancy.DamageGroup != "" {
					group, known := DamageGroupForSpec(p.Class, spec)
					if !known || group != vacancy.DamageGroup {
						continue
					}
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
			case "BENCH":
				return 0
			case "SIGNUP":
				return 1
			default:
				return 2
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
		if item == value {
			return true
		}
	}
	return false
}

func addedString(count int) string {
	return strconv.Itoa(count) + " zusätzliche, bisher ungedeckte Raid-Effekte"
}
