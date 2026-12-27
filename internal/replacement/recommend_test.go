package replacement

import (
	"testing"

	"raid-website/internal/attendance"
	"raid-website/internal/character"
	"raid-website/internal/raidsignup"
	"raid-website/internal/validation"
)

func intPtr(v int) *int { return &v }

func TestRoleForSpec(t *testing.T) {
	tests := []struct {
		class, spec string
		want        validation.AttendanceRole
		ok          bool
	}{
		{"Paladin", "Schutz (Tank)", validation.RoleTank, true},
		{"Paladin", "Heilig", validation.RoleHeal, true},
		{"Paladin", "Vergeltung", validation.RoleDD, true},
		{"Druide", "Wiederherstellung (Baum)", validation.RoleHeal, true},
		{"Druide", "Wilder Kampf (Cat)", validation.RoleDD, true},
		{"Todesritter", "Blut (DD)", validation.RoleDD, true},
		{"Krieger", "Schutz (Tank)", validation.RoleTank, true},
		{"Magier", "Feuer", validation.RoleDD, true},
		{"Magier", "Unbekannt", "", false},
	}
	for _, tt := range tests {
		got, ok := RoleForSpec(tt.class, tt.spec)
		if got != tt.want || ok != tt.ok {
			t.Fatalf("%s / %s: got %q, %v; want %q, %v", tt.class, tt.spec, got, ok, tt.want, tt.ok)
		}
	}
}

func TestRecommendExpandsFromExactMatchToRoleCompatibleAlternative(t *testing.T) {
	minimum := 5400
	input := Input{
		Vacancy: Vacancy{Role: validation.RoleHeal, Class: "Priester", Spec: "Disziplin", MinGearScore: &minimum},
		Attendance: []attendance.Attendance{
			{ID: 1, PlayerID: 2, CharacterID: 20, CharacterName: "BaumHeil", Class: "Druide", Spec: "Wiederherstellung (Baum)", Role: validation.RoleHeal, IsBench: true},
		},
		Signups: []raidsignup.Entry{
			{ID: 1, PlayerID: 3, CharacterID: 30, CharacterName: "Diszi", Class: "Priester", Spec: "Disziplin", Specs: []string{"Disziplin"}, IsAccepted: false},
			{ID: 2, PlayerID: 4, CharacterID: 40, CharacterName: "Holy", Class: "Paladin", Spec: "Heilig", Specs: []string{"Heilig"}, IsAccepted: false},
			{ID: 3, PlayerID: 5, CharacterID: 50, CharacterName: "Abgesagt", Class: "Priester", Spec: "Heilig", Specs: []string{"Heilig"}, IsAccepted: false},
			{ID: 4, PlayerID: 6, CharacterID: 60, CharacterName: "Tank", Class: "Paladin", Spec: "Schutz (Tank)", Specs: []string{"Schutz (Tank)"}, IsAccepted: false},
		},
		Absences: []raidsignup.Absence{{PlayerID: 5, Status: raidsignup.AbsenceDeclined}},
		Characters: []character.Character{
			{ID: 20, GearScore: intPtr(5500)},
			{ID: 30, GearScore: intPtr(5600)},
			{ID: 40, GearScore: intPtr(5300)},
		},
	}
	got := Recommend(input)
	if len(got) != 2 {
		t.Fatalf("got %d candidates, want 2 after strict GearScore filtering: %#v", len(got), got)
	}
	if got[0].CharacterName != "Diszi" || got[0].Stage != 1 || got[0].Score != 100 {
		t.Fatalf("first candidate is not the exact match: %#v", got[0])
	}
	if got[1].CharacterName != "BaumHeil" || got[1].Source != "BENCH" || got[1].Stage != 3 {
		t.Fatalf("bench alternative missing or incorrectly sorted: %#v", got[1])
	}
	if got[1].CharacterName != "BaumHeil" || got[1].Source != "BENCH" {
		t.Fatalf("bench alternative missing after GearScore filtering: %#v", got[1])
	}
}

func TestRecommendDoesNotSuggestNonBenchRosterOrWithdrawnSignup(t *testing.T) {
	got := Recommend(Input{
		Vacancy: Vacancy{Role: validation.RoleDD},
		Attendance: []attendance.Attendance{
			{ID: 1, PlayerID: 1, CharacterID: 10, CharacterName: "AlreadyRaid", Class: "Magier", Spec: "Feuer", Role: validation.RoleDD, IsBench: false},
		},
		Signups: []raidsignup.Entry{
			{PlayerID: 1, CharacterID: 10, CharacterName: "AlreadyRaid", Class: "Magier", Spec: "Feuer", Specs: []string{"Feuer"}},
			{PlayerID: 1, CharacterID: 11, CharacterName: "AlreadyRaidAlt", Class: "Jäger", Spec: "Treffsicherheit", Specs: []string{"Treffsicherheit"}},
			{PlayerID: 2, CharacterID: 20, CharacterName: "Withdrawn", Class: "Jäger", Spec: "Treffsicherheit", Specs: []string{"Treffsicherheit"}, IsWithdrawn: true},
			{PlayerID: 3, CharacterID: 30, CharacterName: "AcceptedNonBench", Class: "Hexer", Spec: "Gebrechen", Specs: []string{"Gebrechen"}, IsAccepted: true},
		},
	})
	if len(got) != 0 {
		t.Fatalf("unexpected candidates: %#v", got)
	}
}

func TestRecommendMarksTentativeAndDoesNotMutateInput(t *testing.T) {
	input := Input{
		Vacancy: Vacancy{Role: validation.RoleHeal},
		Signups: []raidsignup.Entry{
			{PlayerID: 8, CharacterID: 80, CharacterName: "Unsicher", Class: "Priester", Spec: "Heilig", Specs: []string{"Heilig"}},
		},
		Absences: []raidsignup.Absence{{PlayerID: 8, Status: raidsignup.AbsenceTentative}},
	}
	got := Recommend(input)
	if len(got) != 1 || !got[0].Tentative || len(got[0].Warnings) == 0 {
		t.Fatalf("tentative candidate not marked: %#v", got)
	}
	if input.Signups[0].IsWithdrawn {
		t.Fatal("recommendation mutated the signup")
	}
}

func TestRecommendExcludesOutgoingPlayerOnlyForSelectedSeat(t *testing.T) {
	got := Recommend(Input{
		Vacancy: Vacancy{Role: validation.RoleHeal, ExcludedPlayerID: 1},
		Signups: []raidsignup.Entry{
			{PlayerID: 1, CharacterID: 10, CharacterName: "Outgoing", Class: "Priester", Spec: "Heilig", Specs: []string{"Heilig"}},
			{PlayerID: 2, CharacterID: 20, CharacterName: "Other", Class: "Priester", Spec: "Heilig", Specs: []string{"Heilig"}},
		},
	})
	if len(got) != 1 || got[0].PlayerID != 2 {
		t.Fatalf("outgoing player was suggested for their own seat: %#v", got)
	}
}

func TestDamageGroupForSpec(t *testing.T) {
	tests := []struct {
		class, spec, want string
		ok                bool
	}{
		{"Krieger", "Furor", "MDD", true},
		{"Schurke", "Kampf", "MDD", true},
		{"Druide", "Wilder Kampf (Cat)", "MDD", true},
		{"Schamane", "Verstärkung", "MDD", true},
		{"Magier", "Feuer", "RDD", true},
		{"Jäger", "Treffsicherheit", "RDD", true},
		{"Druide", "Gleichgewicht (Eule)", "RDD", true},
		{"Schamane", "Elementar", "RDD", true},
		{"Paladin", "Heilig", "", false},
		{"Druide", "Wiederherstellung (Baum)", "", false},
	}
	for _, test := range tests {
		got, ok := DamageGroupForSpec(test.class, test.spec)
		if got != test.want || ok != test.ok {
			t.Errorf("%s / %s: got %q, %v; want %q, %v", test.class, test.spec, got, ok, test.want, test.ok)
		}
	}
}

func TestRecommendKeepsMDDAndRDDCandidatesInTheirOwnGroups(t *testing.T) {
	input := Input{
		Vacancy: Vacancy{Role: validation.RoleDD, DamageGroup: "MDD"},
		Signups: []raidsignup.Entry{
			{PlayerID: 1, CharacterID: 10, CharacterName: "Nahkampf", Class: "Krieger", Spec: "Furor", Specs: []string{"Furor"}},
			{PlayerID: 2, CharacterID: 20, CharacterName: "Fernkampf", Class: "Magier", Spec: "Feuer", Specs: []string{"Feuer"}},
		},
	}
	got := Recommend(input)
	if len(got) != 1 || got[0].CharacterName != "Nahkampf" {
		t.Fatalf("MDD vacancy returned mixed damage groups: %#v", got)
	}
	input.Vacancy.DamageGroup = "RDD"
	got = Recommend(input)
	if len(got) != 1 || got[0].CharacterName != "Fernkampf" {
		t.Fatalf("RDD vacancy returned mixed damage groups: %#v", got)
	}
}
