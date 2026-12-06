package replacement

import (
	"slices"

	"raid-website/internal/validation"
)

// effectSet describes potential raid effects of a class/spec in WotLK 3.3.5a.
// It is intentionally not a live aura, talent, pet or uptime check.
// effectSet groups potential buffs and debuffs by their shared, non-stacking
// category. Different class/spec providers use the same key when they are
// interchangeable for raid-coverage scoring.
type effectSet struct {
	buffs   map[string]string
	debuffs map[string]string
}

// effectsForSpec is a static WotLK 3.3.5a capability map, not a live check of
// talents, glyphs, pets, totems, auras or encounter uptime. Keep the keys stable:
// they define which providers are treated as equivalent by the search.
func effectsForSpec(className, spec string) effectSet {
	className = validation.NormalizeClassName(className)
	buffs := map[string]string{}
	debuffs := map[string]string{}
	addB := func(key, label string) { buffs[key] = label }
	addD := func(key, label string) { debuffs[key] = label }

	switch className {
	case "Todesritter":
		addB("strength_agility", "Stärke und Beweglichkeit")
		addD("attack_speed_slow", "Angriffstempo des Gegners reduziert")
		if spec == "Blut (Tank)" || spec == "Blut (DD)" {
			addB("ap_percent", "Angriffskraft prozentual")
			addD("attack_power_reduction", "Gegnerische Angriffskraft reduziert")
		}
		if spec == "Blut (Tank)" || spec == "Blut (DD)" || spec == "Frost" {
			addB("melee_haste", "Nahkampftempo")
		}
		if spec == "Unheilig" {
			addD("spell_damage_taken", "Magieschaden auf dem Ziel")
			addD("crit_taken", "Kritische Trefferchance auf dem Ziel")
		}

	case "Druide":
		addB("stats_flat", "Attribute")
		addD("armor_minor", "Rüstungsreduktion (gering)")
		addD("attack_power_reduction", "Gegnerische Angriffskraft reduziert")
		if spec == "Gleichgewicht (Eule)" {
			addB("spell_crit", "Zauberkritische Trefferchance")
			addB("haste_3", "Raidtempo prozentual")
			addD("spell_hit_taken", "Zaubertrefferchance auf dem Ziel")
			addD("spell_damage_taken", "Magieschaden auf dem Ziel")
		}
		if spec == "Wilder Kampf (Cat)" || spec == "Wächter (Tank / Bär)" {
			addB("physical_crit", "Physische kritische Trefferchance")
			addD("bleed_taken", "Blutungsschaden auf dem Ziel")
			addD("attack_speed_slow", "Angriffstempo des Gegners reduziert")
		}

	case "Jäger":
		addD("armor_minor", "Rüstungsreduktion (gering)")
		if spec == "Tierherrschaft" {
			addB("damage_3", "Schaden prozentual")
			addD("armor_major", "Rüstungsreduktion (stark)")
		}
		if spec == "Treffsicherheit" {
			addB("ap_percent", "Angriffskraft prozentual")
			addD("healing_reduction", "Heilung des Gegners reduziert")
		}
		if spec == "Überleben" {
			addB("replenishment", "Erfrischung")
		}

	case "Magier":
		addB("intellect", "Intelligenz")
		if spec == "Arkan" {
			addB("damage_3", "Schaden prozentual")
		}
		if spec == "Feuer" {
			addD("spell_crit_taken", "Zauberkritische Trefferchance auf dem Ziel")
		}
		if spec == "Frost" {
			addB("replenishment", "Erfrischung")
		}

	case "Paladin":
		addB("stats_percent", "Attribute prozentual")
		addB("ap_flat", "Angriffskraft")
		addB("mana_regen", "Manaregeneration")
		if spec == "Schutz (Tank)" {
			addB("damage_reduction", "Schadensreduktion für den Raid")
			addD("attack_speed_slow", "Angriffstempo des Gegners reduziert")
		}
		if spec == "Vergeltung" {
			addB("damage_3", "Schaden prozentual")
			addB("haste_3", "Raidtempo prozentual")
			addB("replenishment", "Erfrischung")
			addD("crit_taken", "Kritische Trefferchance auf dem Ziel")
			addD("attack_power_reduction", "Gegnerische Angriffskraft reduziert")
		}

	case "Priester":
		addB("stamina", "Ausdauer")
		addB("spirit", "Willenskraft")
		addB("physical_damage_reduction", "Physische Schadensreduktion durch Heilproc")
		if spec == "Disziplin" {
			addB("damage_reduction", "Schadensreduktion für den Raid")
		}
		if spec == "Schatten" {
			addB("replenishment", "Erfrischung")
			addD("spell_hit_taken", "Zaubertrefferchance auf dem Ziel")
		}

	case "Schamane":
		addB("strength_agility", "Stärke und Beweglichkeit")
		addB("spell_haste", "Zaubertempo")
		addB("mana_regen", "Manaregeneration")
		addB("raid_haste_burst", "Kampfrausch / Heldentum")
		if spec == "Elementar" {
			addB("spell_power", "Zaubermacht")
			addB("spell_crit", "Zauberkritische Trefferchance")
			addD("crit_taken", "Kritische Trefferchance auf dem Ziel")
		}
		if spec == "Verstärkung" {
			addB("ap_percent", "Angriffskraft prozentual")
			addB("melee_haste", "Nahkampftempo")
		}

	case "Schurke":
		addD("armor_major", "Rüstungsreduktion (stark)")
		addD("healing_reduction", "Heilung des Gegners reduziert")
		if spec == "Meucheln" {
			addD("crit_taken", "Kritische Trefferchance auf dem Ziel")
		}
		if spec == "Kampf" {
			addD("physical_damage_taken", "Physischer Schaden auf dem Ziel")
		}

	case "Hexer":
		addB("intellect", "Intelligenz")
		addB("spirit", "Willenskraft")
		addB("stamina", "Ausdauer")
		addD("armor_minor", "Rüstungsreduktion (gering)")
		addD("attack_power_reduction", "Gegnerische Angriffskraft reduziert")
		addD("spell_damage_taken", "Magieschaden auf dem Ziel")
		addD("cast_speed_slow", "Zaubertempo des Gegners reduziert")
		if spec == "Dämonologie" {
			addB("spell_power", "Zaubermacht")
		}
		addD("spell_crit_taken", "Zauberkritische Trefferchance auf dem Ziel")

	case "Krieger":
		addB("ap_flat", "Angriffskraft")
		addB("stamina", "Ausdauer")
		addD("armor_major", "Rüstungsreduktion (stark)")
		addD("attack_power_reduction", "Gegnerische Angriffskraft reduziert")
		addD("attack_speed_slow", "Angriffstempo des Gegners reduziert")
		if spec == "Waffen" {
			addD("physical_damage_taken", "Physischer Schaden auf dem Ziel")
			addD("bleed_taken", "Blutungsschaden auf dem Ziel")
			addD("healing_reduction", "Heilung des Gegners reduziert")
		}
		if spec == "Furor" {
			addB("physical_crit", "Physische kritische Trefferchance")
		}
	}

	return effectSet{buffs: buffs, debuffs: debuffs}
}

func effectLabels(set map[string]string) []string {
	out := make([]string, 0, len(set))
	for _, label := range set {
		out = append(out, label)
	}
	slices.Sort(out)
	return out
}

// effectCoverage returns only categories the remaining raid does not already
// have. Each shared key contributes at most once to the candidate's score.
func effectCoverage(candidate, current map[string]string) []string {
	out := make([]string, 0)
	for key, label := range candidate {
		if _, covered := current[key]; !covered {
			out = append(out, label)
		}
	}
	slices.Sort(out)
	return out
}
