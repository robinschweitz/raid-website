package replacement

import (
	"context"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"raid-website/internal/attendance"
	"raid-website/internal/raid"
	"raid-website/internal/raidsignup"
	"raid-website/internal/validation"
)

// MinDirectoryQueryLength is the shortest text the directory search accepts.
const MinDirectoryQueryLength = 2

// History summarizes a player's appearances in the most comparable completed raids.
type History struct {
	Appearances  int
	LastPlayedAt *time.Time
}

// currentEffects returns the effects the raid keeps without the selected seat. Bench
// rows do not count.
func currentEffects(roster []attendance.Attendance, targetID int64) (map[string]string, map[string]string) {
	buffs, debuffs := map[string]string{}, map[string]string{}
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

// SearchCandidates returns the ordered candidates for a vacancy from the raid's bench
// and open signups. A directory query also searches all active characters. It never
// writes (FR-13.18).
func (s *RequestService) SearchCandidates(ctx context.Context, current *raid.Raid, in Input, targetAttendanceID int64, directoryQuery string) ([]Candidate, error) {
	query := strings.ToLower(strings.TrimSpace(directoryQuery))
	if query != "" && utf8.RuneCountInString(query) < MinDirectoryQueryLength {
		return nil, ErrRequestInvalid
	}
	profiles, err := activeReplacementProfiles(ctx, s.db)
	if err != nil {
		return nil, err
	}
	history, err := replacementHistoryForRaid(ctx, s.db, current)
	if err != nil {
		return nil, err
	}

	candidates := Recommend(in)
	if query != "" {
		candidates = append(candidates, directoryCandidates(in, profiles, candidates, query)...)
	}

	byCharacter := make(map[int64]candidateProfile, len(profiles))
	for _, p := range profiles {
		byCharacter[p.CharacterID] = p
	}
	tentative := playersWithAbsence(in.Absences, raidsignup.AbsenceTentative)
	coveredBuffs, coveredDebuffs := currentEffects(in.Attendance, targetAttendanceID)
	result := make([]Candidate, 0, len(candidates))
	for _, c := range candidates {
		p, ok := byCharacter[c.CharacterID]
		if !ok || p.PlayerID != c.PlayerID {
			continue
		}
		if v := in.Vacancy.MinGearScore; v != nil && (p.GearScore == nil || *p.GearScore < *v) {
			continue
		}
		c.CharacterName = p.CharacterName
		c.GearScore = p.GearScore
		c.IsGuest = p.PlayerRole == validation.RoleGuest
		c.CanRequest = p.Username != nil && strings.TrimSpace(*p.Username) != ""
		if tentative[c.PlayerID] {
			c.Warnings = append(c.Warnings, "Hat sich als unsicher gemeldet")
		}
		if !c.CanRequest {
			c.Warnings = append(c.Warnings, "Hat kein Login und kann nicht angefragt werden")
		}
		h := history[c.PlayerID]
		c.RecentAttendanceCount, c.LastPlayedAt = h.Appearances, h.LastPlayedAt
		set := effectsForSpec(c.Class, c.Spec)
		c.Buffs, c.Debuffs = effectLabels(set.buffs), effectLabels(set.debuffs)
		c.NewBuffs = effectCoverage(set.buffs, coveredBuffs)
		c.NewDebuffs = effectCoverage(set.debuffs, coveredDebuffs)
		result = append(result, c)
	}
	sortCandidates(result)
	return result, nil
}

// directoryCandidates returns active characters whose character or player name
// contains query and that are not already among the found candidates.
func directoryCandidates(in Input, profiles []candidateProfile, found []Candidate, query string) []Candidate {
	excluded := playersWithAbsence(in.Absences, raidsignup.AbsenceDeclined)
	excluded[in.Vacancy.ExcludedPlayerID] = true
	for _, row := range in.Attendance {
		if !row.IsBench {
			excluded[row.PlayerID] = true
		}
	}
	result := []Candidate{}
	for _, p := range profiles {
		if excluded[p.PlayerID] ||
			(!strings.Contains(strings.ToLower(p.CharacterName), query) && !strings.Contains(strings.ToLower(p.PlayerName), query)) {
			continue
		}
		specs := []string{p.MainSpec}
		if p.SecondSpec != "" && p.SecondSpec != p.MainSpec {
			specs = append(specs, p.SecondSpec)
		}
		for _, spec := range specs {
			if slices.ContainsFunc(found, func(c Candidate) bool { return c.CharacterID == p.CharacterID && c.Spec == spec }) {
				continue
			}
			if c, ok := newCandidate(in.Vacancy, p.PlayerID, p.CharacterID, p.CharacterName, p.Class, spec, "DIRECTORY"); ok {
				result = append(result, c)
			}
		}
	}
	return result
}
