package replacement

import (
	"cmp"
	"slices"
	"strings"
	"time"

	"raid-website/internal/attendance"
	"raid-website/internal/raidsignup"
	"raid-website/internal/validation"
)

// Damage groups of the raid roster (FR-13.9).
const (
	DamageMelee  = "MELEE"
	DamageRanged = "RANGED"
)

// Vacancy describes the seat a replacement is wanted for.
type Vacancy struct {
	Role             validation.AttendanceRole
	Class            string
	Spec             string
	MinGearScore     *int
	ExcludedPlayerID int64
	// DamageGroup is the group of the selected DD seat, or empty when unknown.
	// It only orders candidates; the other group stays available (ADR 131).
	DamageGroup string
}

// Input is the raid state a recommendation is built from.
type Input struct {
	Attendance []attendance.Attendance
	Signups    []raidsignup.Entry
	Absences   []raidsignup.Absence
	Vacancy    Vacancy
}

// Candidate is one advisory suggestion for a vacancy.
type Candidate struct {
	PlayerID              int64                     `json:"player_id"`
	CharacterID           int64                     `json:"character_id"`
	CharacterName         string                    `json:"character_name"`
	Class                 string                    `json:"class"`
	Spec                  string                    `json:"spec"`
	Role                  validation.AttendanceRole `json:"role"`
	Source                string                    `json:"source"`
	Stage                 int                       `json:"stage"`
	OtherDamageGroup      bool                      `json:"other_damage_group"`
	GearScore             *int                      `json:"gear_score"`
	CanRequest            bool                      `json:"can_request"`
	IsGuest               bool                      `json:"is_guest"`
	RecentAttendanceCount int                       `json:"recent_attendance_count"`
	LastPlayedAt          *time.Time                `json:"last_played_at"`
	Buffs                 []string                  `json:"buffs"`
	Debuffs               []string                  `json:"debuffs"`
	NewBuffs              []string                  `json:"new_buffs"`
	NewDebuffs            []string                  `json:"new_debuffs"`
	Warnings              []string                  `json:"warnings"`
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

// DamageGroupForSpec returns the melee or ranged group of a damage spec. It returns
// false for other roles and unknown specs rather than guessing.
func DamageGroupForSpec(className, spec string) (string, bool) {
	role, ok := RoleForSpec(className, spec)
	if !ok || role != validation.RoleDD {
		return "", false
	}
	switch validation.NormalizeClassName(className) {
	case "Todesritter", "Krieger", "Paladin", "Schurke":
		return DamageMelee, true
	case "Jäger", "Magier", "Hexer", "Priester":
		return DamageRanged, true
	}
	switch strings.TrimSpace(spec) {
	case "Wilder Kampf (Cat)", "Verstärkung":
		return DamageMelee, true
	case "Gleichgewicht (Eule)", "Elementar":
		return DamageRanged, true
	}
	return "", false
}

// newCandidate returns the candidate for one character spec, or false when the
// spec does not fill the wanted role.
func newCandidate(v Vacancy, playerID, characterID int64, name, className, spec, source string) (Candidate, bool) {
	role, ok := RoleForSpec(className, spec)
	if !ok || role != v.Role {
		return Candidate{}, false
	}
	c := Candidate{
		PlayerID: playerID, CharacterID: characterID, CharacterName: name,
		Class: validation.NormalizeClassName(className), Spec: spec, Role: role, Source: source,
		Stage: 3, Warnings: []string{},
	}
	if v.Class != "" && c.Class == v.Class {
		c.Stage = 2
		if v.Spec != "" && spec == v.Spec {
			c.Stage = 1
		}
	}
	if group, known := DamageGroupForSpec(className, spec); known && v.DamageGroup != "" && group != v.DamageGroup {
		c.OtherDamageGroup = true
		if group == DamageRanged {
			c.Warnings = append(c.Warnings, "Fernkampf für einen Nahkampfplatz")
		} else {
			c.Warnings = append(c.Warnings, "Nahkampf für einen Fernkampfplatz")
		}
	}
	return c, true
}

// Recommend returns the candidates from the raid's bench and its open signups,
// unsorted. It never changes signup or attendance data.
func Recommend(in Input) []Candidate {
	declined := playersWithAbsence(in.Absences, raidsignup.AbsenceDeclined)
	result := []Candidate{}
	add := func(playerID, characterID int64, name, className, spec, source string) {
		if declined[playerID] || playerID == in.Vacancy.ExcludedPlayerID {
			return
		}
		if slices.ContainsFunc(result, func(c Candidate) bool { return c.CharacterID == characterID && c.Spec == spec }) {
			return
		}
		if c, ok := newCandidate(in.Vacancy, playerID, characterID, name, className, spec, source); ok {
			result = append(result, c)
		}
	}

	inRaid := map[int64]bool{}
	for _, row := range in.Attendance {
		if !row.IsBench {
			inRaid[row.PlayerID] = true
		}
	}
	benched := map[int64]bool{}
	for _, row := range in.Attendance {
		if !row.IsBench || inRaid[row.PlayerID] {
			continue
		}
		benched[row.PlayerID] = true
		add(row.PlayerID, row.CharacterID, row.CharacterName, row.Class, row.Spec, "BENCH")
		// A bench row that came from a signup can also bring the other signed-up specs.
		for _, signup := range in.Signups {
			if signup.AttendanceID == row.ID && signup.IsAccepted && !signup.IsWithdrawn {
				for _, spec := range signupSpecs(signup) {
					add(row.PlayerID, row.CharacterID, row.CharacterName, row.Class, spec, "BENCH")
				}
			}
		}
	}
	for _, signup := range in.Signups {
		if signup.IsWithdrawn || signup.IsAccepted || benched[signup.PlayerID] || inRaid[signup.PlayerID] {
			continue
		}
		for _, spec := range signupSpecs(signup) {
			add(signup.PlayerID, signup.CharacterID, signup.CharacterName, signup.Class, spec, "SIGNUP")
		}
	}
	return result
}

// signupSpecs returns the signed-up specs; older signups carry a single spec.
func signupSpecs(signup raidsignup.Entry) []string {
	if len(signup.Specs) == 0 && signup.Spec != "" {
		return []string{signup.Spec}
	}
	return signup.Specs
}

func playersWithAbsence(absences []raidsignup.Absence, status string) map[int64]bool {
	out := map[int64]bool{}
	for _, absence := range absences {
		if absence.Status == status {
			out[absence.PlayerID] = true
		}
	}
	return out
}

var sourceRank = map[string]int{"BENCH": 0, "SIGNUP": 1, "DIRECTORY": 2}

// sortCandidates orders by damage group, fit stage, new raid effects, fewest recent
// raids, longest pause, source, and gear score (FR-13.17).
func sortCandidates(candidates []Candidate) {
	slices.SortStableFunc(candidates, func(a, b Candidate) int {
		return cmp.Or(
			compareBool(a.OtherDamageGroup, b.OtherDamageGroup),
			cmp.Compare(a.Stage, b.Stage),
			cmp.Compare(len(b.NewBuffs)+len(b.NewDebuffs), len(a.NewBuffs)+len(a.NewDebuffs)),
			cmp.Compare(a.RecentAttendanceCount, b.RecentAttendanceCount),
			compareLastPlayed(a.LastPlayedAt, b.LastPlayedAt),
			cmp.Compare(sourceRank[a.Source], sourceRank[b.Source]),
			cmp.Compare(gearScore(b), gearScore(a)),
			strings.Compare(strings.ToLower(a.CharacterName), strings.ToLower(b.CharacterName)),
			cmp.Compare(a.CharacterID, b.CharacterID),
			strings.Compare(a.Spec, b.Spec),
		)
	})
}

func compareBool(a, b bool) int {
	switch {
	case a == b:
		return 0
	case b:
		return -1
	default:
		return 1
	}
}

// compareLastPlayed puts players who never played first, then the longest pause.
func compareLastPlayed(a, b *time.Time) int {
	if a == nil || b == nil {
		return compareBool(a != nil, b != nil)
	}
	return a.Compare(*b)
}

func gearScore(c Candidate) int {
	if c.GearScore == nil {
		return -1
	}
	return *c.GearScore
}
