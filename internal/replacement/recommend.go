package replacement

import (
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"

	"raid-website/internal/attendance"
	"raid-website/internal/character"
	"raid-website/internal/raidsignup"
	"raid-website/internal/validation"
)

type Vacancy struct {
	Role             validation.AttendanceRole
	Class            string
	Spec             string
	MinGearScore     *int
	ExcludedPlayerID int64
	// DamageGroup is MDD or RDD for a selected DD seat; empty keeps generic role-only searches.
	DamageGroup string
}

type Input struct {
	Attendance []attendance.Attendance
	Signups    []raidsignup.Entry
	Absences   []raidsignup.Absence
	Characters []character.Character
	Vacancy    Vacancy
}

type Candidate struct {
	PlayerID              int64                     `json:"player_id"`
	CharacterID           int64                     `json:"character_id"`
	CharacterName         string                    `json:"character_name"`
	Class                 string                    `json:"class"`
	Spec                  string                    `json:"spec"`
	Role                  validation.AttendanceRole `json:"role"`
	Source                string                    `json:"source"`
	Stage                 int                       `json:"stage"`
	Score                 int                       `json:"score"`
	GearScore             *int                      `json:"gear_score"`
	Tentative             bool                      `json:"tentative"`
	CanRequest            bool                      `json:"can_request"`
	IsGuest               bool                      `json:"is_guest"`
	RecentAttendanceCount int                       `json:"recent_attendance_count"`
	CoverageScore         int                       `json:"coverage_score"`
	LastPlayedAt          *time.Time                `json:"last_played_at"`
	Buffs                 []string                  `json:"buffs"`
	Debuffs               []string                  `json:"debuffs"`
	NewBuffs              []string                  `json:"new_buffs"`
	NewDebuffs            []string                  `json:"new_debuffs"`
	Reasons               []string                  `json:"reasons"`
	Warnings              []string                  `json:"warnings"`
	TargetPlayerDeclined  bool                      `json:"target_player_declined"`
}

// RoleForSpec maps the German class/spec names stored by the WotLK 3.3.5a
// character directory to the raid's Tank, Heiler or DD role.
func RoleForSpec(className, spec string) (validation.AttendanceRole, bool) {
	className = validation.NormalizeClassName(className)
	spec = strings.TrimSpace(spec)
	knownSpecs, knownClass := validation.ClassSpecs[className]
	if !knownClass || !slices.Contains(knownSpecs, spec) {
		return "", false
	}
	switch className {
	case "Todesritter":
		if spec == "Blut (Tank)" {
			return validation.RoleTank, true
		}
		if slices.Contains([]string{"Blut (DD)", "Frost", "Unheilig"}, spec) {
			return validation.RoleDD, true
		}
	case "Druide":
		switch spec {
		case "Wächter (Tank / Bär)":
			return validation.RoleTank, true
		case "Wiederherstellung (Baum)":
			return validation.RoleHeal, true
		case "Wilder Kampf (Cat)", "Gleichgewicht (Eule)":
			return validation.RoleDD, true
		}
	case "Jäger", "Magier", "Hexer", "Schurke":
		if spec != "" {
			return validation.RoleDD, true
		}
	case "Paladin":
		switch spec {
		case "Heilig":
			return validation.RoleHeal, true
		case "Schutz (Tank)":
			return validation.RoleTank, true
		case "Vergeltung":
			return validation.RoleDD, true
		}
	case "Priester":
		switch spec {
		case "Disziplin", "Heilig":
			return validation.RoleHeal, true
		case "Schatten":
			return validation.RoleDD, true
		}
	case "Schamane":
		switch spec {
		case "Wiederherstellung":
			return validation.RoleHeal, true
		case "Elementar", "Verstärkung":
			return validation.RoleDD, true
		}
	case "Krieger":
		switch spec {
		case "Schutz (Tank)":
			return validation.RoleTank, true
		case "Waffen", "Furor":
			return validation.RoleDD, true
		}
	}
	return "", false
}

// DamageGroupForSpec classifies WotLK 3.3.5a damage specializations into the
// melee/ranged groups used by the raid roster. It returns false for non-DD or
// unknown specializations rather than guessing.
func DamageGroupForSpec(className, spec string) (string, bool) {
	role, ok := RoleForSpec(className, spec)
	if !ok || role != validation.RoleDD {
		return "", false
	}
	className = validation.NormalizeClassName(className)
	spec = strings.TrimSpace(spec)
	switch className {
	case "Todesritter", "Krieger", "Paladin", "Schurke":
		return "MDD", true
	case "Jäger", "Magier", "Hexer", "Priester":
		return "RDD", true
	case "Druide":
		switch {
		case strings.HasPrefix(spec, "Wilder Kampf"):
			return "MDD", true
		case strings.HasPrefix(spec, "Gleichgewicht"):
			return "RDD", true
		}
	case "Schamane":
		switch spec {
		case "Verstärkung":
			return "MDD", true
		case "Elementar":
			return "RDD", true
		}
	}
	return "", false
}

// Recommend returns read-only candidates from this raid's Ersatzbank and its
// currently open signups. It never mutates signup or attendance data.
func Recommend(in Input) []Candidate {
	characters := make(map[int64]character.Character, len(in.Characters))
	for _, c := range in.Characters {
		characters[c.ID] = c
	}

	declined := map[int64]bool{}
	tentative := map[int64]bool{}
	for _, absence := range in.Absences {
		switch absence.Status {
		case raidsignup.AbsenceDeclined:
			declined[absence.PlayerID] = true
		case raidsignup.AbsenceTentative:
			tentative[absence.PlayerID] = true
		}
	}

	added := map[string]bool{}
	result := []Candidate{}
	add := func(playerID, characterID int64, name, className, spec, source string) {
		if declined[playerID] || playerID == in.Vacancy.ExcludedPlayerID || name == "" || className == "" || spec == "" {
			return
		}
		role, ok := RoleForSpec(className, spec)
		if !ok || role != in.Vacancy.Role {
			return
		}
		if in.Vacancy.DamageGroup != "" {
			group, known := DamageGroupForSpec(className, spec)
			if !known || group != in.Vacancy.DamageGroup {
				return
			}
		}
		key := strconv.FormatInt(characterID, 10) + ":" + spec
		if added[key] {
			return
		}
		added[key] = true

		className = validation.NormalizeClassName(className)
		stage, score, reasons := candidateStage(in.Vacancy, className, spec)

		candidate := Candidate{
			PlayerID: playerID, CharacterID: characterID, CharacterName: name,
			Class: className, Spec: spec, Role: role, Source: source,
			Stage: stage, Score: score, Tentative: tentative[playerID],
			Reasons: reasons, Warnings: []string{},
		}
		if c, exists := characters[characterID]; exists {
			candidate.GearScore = c.GearScore
		}
		if in.Vacancy.MinGearScore != nil && (candidate.GearScore == nil || *candidate.GearScore < *in.Vacancy.MinGearScore) {
			return
		}
		if candidate.Tentative {
			candidate.Warnings = append(candidate.Warnings, "Spieler ist als unsicher gemeldet")
		}
		if in.Vacancy.MinGearScore != nil {
			if candidate.GearScore == nil {
				candidate.Warnings = append(candidate.Warnings, "Gearscore ist nicht hinterlegt")
			} else if *candidate.GearScore < *in.Vacancy.MinGearScore {
				candidate.Warnings = append(candidate.Warnings, "Gearscore liegt unter der Raidvorgabe")
			} else {
				candidate.Reasons = append(candidate.Reasons, "Gearscore erfüllt die Raidvorgabe")
			}
		}
		if source == "BENCH" {
			candidate.Reasons = append(candidate.Reasons, "Bereits auf der Ersatzbank")
		}
		result = append(result, candidate)
	}

	benchPlayers := map[int64]bool{}
	rosteredPlayers := map[int64]bool{}
	for _, row := range in.Attendance {
		if !row.IsBench {
			rosteredPlayers[row.PlayerID] = true
			continue
		}
		benchPlayers[row.PlayerID] = true
		add(row.PlayerID, row.CharacterID, row.CharacterName, row.Class, row.Spec, "BENCH")
		// A benched signup may contain another explicitly signed-up spec. Do not
		// silently suggest an unregistered second spec.
		for _, signup := range in.Signups {
			if signup.AttendanceID == row.ID && signup.IsAccepted && !signup.IsWithdrawn {
				specs := signup.Specs
				if len(specs) == 0 && signup.Spec != "" {
					specs = []string{signup.Spec}
				}
				for _, spec := range specs {
					add(row.PlayerID, row.CharacterID, row.CharacterName, row.Class, spec, "BENCH")
				}
			}
		}
	}

	for _, signup := range in.Signups {
		if signup.IsWithdrawn || signup.IsAccepted || benchPlayers[signup.PlayerID] || rosteredPlayers[signup.PlayerID] {
			continue
		}
		specs := signup.Specs
		if len(specs) == 0 && signup.Spec != "" {
			specs = []string{signup.Spec}
		}
		for _, spec := range specs {
			add(signup.PlayerID, signup.CharacterID, signup.CharacterName, signup.Class, spec, "SIGNUP")
		}
	}

	sort.SliceStable(result, func(i, j int) bool {
		a, b := result[i], result[j]
		if a.Stage != b.Stage {
			return a.Stage < b.Stage
		}
		if a.Source != b.Source {
			return a.Source == "BENCH"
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
			return a.CharacterName < b.CharacterName
		}
		if a.PlayerID != b.PlayerID {
			return a.PlayerID < b.PlayerID
		}
		return a.CharacterID < b.CharacterID
	})
	return result
}
