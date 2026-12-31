package replacement

import (
	"testing"

	"raid-website/internal/attendance"
	"raid-website/internal/raidsignup"
	"raid-website/internal/validation"
)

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
	input := Input{
		Vacancy: Vacancy{Role: validation.RoleHeal, Class: "Priester", Spec: "Disziplin"},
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
	}
	got := Recommend(input)
	sortCandidates(got)
	want := []struct {
		name, source string
		stage        int
	}{{"Diszi", "SIGNUP", 1}, {"BaumHeil", "BENCH", 3}, {"Holy", "SIGNUP", 3}}
	if len(got) != len(want) {
		t.Fatalf("got %d candidates, want %d: %#v", len(got), len(want), got)
	}
	for i, w := range want {
		if got[i].CharacterName != w.name || got[i].Source != w.source || got[i].Stage != w.stage {
			t.Errorf("candidate %d: got %#v, want %+v", i, got[i], w)
		}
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
		{"Krieger", "Furor", DamageMelee, true},
		{"Schurke", "Kampf", DamageMelee, true},
		{"Druide", "Wilder Kampf (Cat)", DamageMelee, true},
		{"Schamane", "Verstärkung", DamageMelee, true},
		{"Magier", "Feuer", DamageRanged, true},
		{"Jäger", "Treffsicherheit", DamageRanged, true},
		{"Druide", "Gleichgewicht (Eule)", DamageRanged, true},
		{"Schamane", "Elementar", DamageRanged, true},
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

// FR-13.17: the damage group orders candidates, but the other group stays available.
func TestOtherDamageGroupIsListedLast(t *testing.T) {
	input := Input{
		Signups: []raidsignup.Entry{
			{PlayerID: 1, CharacterID: 10, CharacterName: "Nahkampf", Class: "Krieger", Spec: "Furor", Specs: []string{"Furor"}},
			{PlayerID: 2, CharacterID: 20, CharacterName: "Fernkampf", Class: "Magier", Spec: "Feuer", Specs: []string{"Feuer"}},
		},
	}
	for group, first := range map[string]string{DamageMelee: "Nahkampf", DamageRanged: "Fernkampf"} {
		input.Vacancy = Vacancy{Role: validation.RoleDD, DamageGroup: group}
		got := Recommend(input)
		sortCandidates(got)
		if len(got) != 2 || got[0].CharacterName != first {
			t.Fatalf("%s seat: want both candidates with %s first: %#v", group, first, got)
		}
		if got[0].OtherDamageGroup || !got[1].OtherDamageGroup || len(got[1].Warnings) != 1 {
			t.Fatalf("%s seat: only the second candidate should be marked: %#v", group, got)
		}
	}
	input.Vacancy = Vacancy{Role: validation.RoleDD}
	for _, c := range Recommend(input) {
		if c.OtherDamageGroup {
			t.Fatalf("a seat without a known group must not mark anyone: %#v", c)
		}
	}
}
