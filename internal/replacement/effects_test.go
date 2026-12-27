package replacement

import "testing"

func TestWotLKEffectGroupsShareEquivalentProviders(t *testing.T) {
	tests := []struct {
		name       string
		leftClass  string
		leftSpec   string
		rightClass string
		rightSpec  string
		group      string
	}{
		{
			name:      "attack power percentage",
			leftClass: "Todesritter", leftSpec: "Blut (DD)",
			rightClass: "Jäger", rightSpec: "Treffsicherheit",
			group: "ap_percent",
		},
		{
			name:      "melee haste",
			leftClass: "Todesritter", leftSpec: "Frost",
			rightClass: "Schamane", rightSpec: "Verstärkung",
			group: "melee_haste",
		},
		{
			name:      "spell damage taken",
			leftClass: "Druide", leftSpec: "Gleichgewicht (Eule)",
			rightClass: "Hexer", rightSpec: "Gebrechen",
			group: "spell_damage_taken",
		},
		{
			name:      "major armor reduction",
			leftClass: "Schurke", leftSpec: "Kampf",
			rightClass: "Krieger", rightSpec: "Schutz (Tank)",
			group: "armor_major",
		},
		{
			name:      "bleed damage taken",
			leftClass: "Druide", leftSpec: "Wilder Kampf (Cat)",
			rightClass: "Krieger", rightSpec: "Waffen",
			group: "bleed_taken",
		},
		{
			name:      "generic critical chance taken",
			leftClass: "Paladin", leftSpec: "Vergeltung",
			rightClass: "Todesritter", rightSpec: "Unheilig",
			group: "crit_taken",
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			left := effectsForSpec(test.leftClass, test.leftSpec)
			right := effectsForSpec(test.rightClass, test.rightSpec)
			if _, ok := left.buffs[test.group]; !ok {
				if _, ok = left.debuffs[test.group]; !ok {
					t.Fatalf("%s missing from %s / %s", test.group, test.leftClass, test.leftSpec)
				}
			}
			if _, ok := right.buffs[test.group]; !ok {
				if _, ok = right.debuffs[test.group]; !ok {
					t.Fatalf("%s missing from %s / %s", test.group, test.rightClass, test.rightSpec)
				}
			}
		})
	}
}

func TestEffectCoverageCountsAnEquivalentGroupOnlyOnce(t *testing.T) {
	candidate := map[string]string{
		"ap_percent":  "Angriffskraft prozentual",
		"melee_haste": "Nahkampftempo",
	}
	current := map[string]string{
		"melee_haste": "Nahkampftempo",
	}
	got := effectCoverage(candidate, current)
	if len(got) != 1 || got[0] != "Angriffskraft prozentual" {
		t.Fatalf("unexpected uncovered groups: %#v", got)
	}
}

func TestWotLKEffectLabelsAreStableAndSorted(t *testing.T) {
	got := effectLabels(map[string]string{
		"z": "Zweiter Effekt",
		"a": "Erster Effekt",
	})
	if len(got) != 2 || got[0] != "Erster Effekt" || got[1] != "Zweiter Effekt" {
		t.Fatalf("effect labels are not sorted: %#v", got)
	}
}

func TestBloodDeathKnightDoesNotClaimFrostOnlyEffects(t *testing.T) {
	effects := effectsForSpec("Todesritter", "Blut (Tank)")
	if _, ok := effects.buffs["melee_haste"]; ok {
		t.Fatal("Blood DK must not provide Improved Icy Talons melee haste")
	}
	if _, ok := effects.debuffs["attack_power_reduction"]; ok {
		t.Fatal("Blood DK must not claim the attack-power-reduction effect")
	}
	if _, ok := effects.buffs["ap_percent"]; !ok {
		t.Fatal("Blood DK should retain its attack-power percentage buff")
	}
}
