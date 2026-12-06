package replacement

import (
	"slices"

	"raid-website/internal/validation"
)

// effectSet contains potential WotLK 3.3.5a raid effects. Keys identify
// non-stacking categories; labels are what the roster UI displays. This is
// class/spec capability, not a check of talents, pets, auras or uptime.
type effectSet struct {
	buffs map[string]string
	debuffs map[string]string
}

func effectsForSpec(className, spec string) effectSet {
	className = validation.NormalizeClassName(className)
	buffs := map[string]string{}
	debuffs := map[string]string{}
	addB := func(key, label string) { buffs[key] = label }
	addD := func(key, label string) { debuffs[key] = label }

	switch className {
	case "Todesritter":
		addB("stats", "Attribute")
		addB("ap_percent", "Angriffskraft prozentual")
		if spec == "Frost" {
			addB("melee_haste", "Nahkampftempo")
		}
		if spec == "Unheilig" {
			addD("spell_damage_taken", "Magieschaden auf dem Ziel")
		}
		if spec == "Blut (Tank)" || spec == "Blut (DD)" {
			addD("attack_power_reduction", "Gegnerische Angriffskraft reduziert")
		}
		if spec == "Blut (Tank)" {
			addD("attack_speed_slow", "Angriffstempo des Gegners reduziert")
		}
	case "Druide":
		addB("stats", "Attribute")
		if spec == "Wiederherstellung (Baum)" {
			addB("mana_regen", "Manaregeneration")
			addB("spell_haste", "Zaubertempo")
		}
		if spec == "Gleichgewicht (Eule)" {
			addB("spell_crit", "Zauberkritische Trefferchance")
			addB("spell_haste", "Zaubertempo")
			addB("spell_damage", "Zauberschaden prozentual")
			addB("raid_haste_3", "Raidtempo prozentual")
			addD("spell_hit_taken", "Zaubertrefferchance auf dem Ziel")
			addD("armor_minor", "Rüstungsreduktion (gering)")
			addD("spell_damage_taken", "Magieschaden auf dem Ziel")
		}
		addD("armor_minor", "Rüstungsreduktion (gering)")
		if spec == "Wilder Kampf (Cat)" || spec == "Wächter (Tank / Bär)" {
			addB("melee_crit", "Nahkampfkritische Trefferchance")
			addD("armor_major", "Rüstungsreduktion (stark)")
			addD("bleed_taken", "Blutungsschaden auf dem Ziel")
		}
		if spec == "Wächter (Tank / Bär)" {
			addD("attack_speed_slow", "Angriffstempo des Gegners reduziert")
			addD("attack_power_reduction", "Gegnerische Angriffskraft reduziert")
		}
	case "Jäger":
		addB("ap_percent", "Angriffskraft prozentual")
		if spec == "Überleben" || spec == "Überlebenskunst" {
			addB("replenishment", "Erfrischung")
		}
		if spec == "Tierherrschaft" {
			addB("damage_percent", "Schaden prozentual")
		}
		if spec == "Treffsicherheit" {
			addD("healing_reduction", "Heilung des Gegners reduziert")
		}
	case "Magier":
		addB("intellect", "Intelligenz")
		if spec == "Arkan" {
			addB("damage_percent", "Schaden prozentual")
			addD("spell_crit_taken", "Zauberkritische Trefferchance auf dem Ziel")
		}
		if spec == "Feuer" {
			addD("spell_crit_taken", "Zauberkritische Trefferchance auf dem Ziel")
		}
		if spec == "Frost" {
			addD("attack_speed_slow", "Angriffstempo des Gegners reduziert")
			addD("cast_speed_slow", "Zaubertempo des Gegners reduziert")
		}
	case "Paladin":
		addB("stats", "Attribute")
		if spec == "Vergeltung" {
			addB("damage_percent", "Schaden prozentual")
			addB("raid_haste_3", "Raidtempo prozentual")
			addB("replenishment", "Erfrischung")
			addD("crit_taken", "Kritische Trefferchance auf dem Ziel")
			addD("attack_speed_slow", "Angriffstempo des Gegners reduziert")
		}
		if spec == "Schutz (Tank)" {
			addB("damage_reduction", "Schadensreduktion für den Raid")
			addD("attack_power_reduction", "Gegnerische Angriffskraft reduziert")
			addD("attack_speed_slow", "Angriffstempo des Gegners reduziert")
		}
	case "Priester":
		addB("stamina", "Ausdauer")
		addB("spirit", "Willenskraft")
		if spec == "Disziplin" {
			addB("damage_reduction", "Schadensreduktion für den Raid")
		}
		if spec == "Schatten" {
			addB("replenishment", "Erfrischung")
			addD("spell_hit_taken", "Zaubertrefferchance auf dem Ziel")
			addD("spell_damage_taken", "Magieschaden auf dem Ziel")
		}
	case "Schamane":
		addB("spell_haste", "Zaubertempo")
		addB("mana_regen", "Manaregeneration")
		if spec == "Elementar" {
			addB("spell_power", "Zaubermacht")
			addB("spell_crit", "Zauberkritische Trefferchance")
			addD("spell_crit_taken", "Zauberkritische Trefferchance auf dem Ziel")
		}
		if spec == "Verstärkung" {
			addB("melee_haste", "Nahkampftempo")
			addB("ap_percent", "Angriffskraft prozentual")
			addB("ap_flat", "Angriffskraft")
		}
	case "Schurke":
		if spec == "Kampf" || spec == "Täuschung" || spec == "Meucheln" {
			addD("armor_major", "Rüstungsreduktion (stark)")
			addD("physical_damage_taken", "Physischer Schaden auf dem Ziel")
			addD("crit_taken", "Kritische Trefferchance auf dem Ziel")
		}
	case "Hexer":
		addB("stamina", "Ausdauer")
		addD("spell_damage_taken", "Magieschaden auf dem Ziel")
		if spec == "Dämonologie" {
			addB("spell_power", "Zaubermacht")
		}
		if spec == "Gebrechen" {
			addD("cast_speed_slow", "Zaubertempo des Gegners reduziert")
		}
	case "Krieger":
		addB("ap_flat", "Angriffskraft")
		if spec == "Waffen" {
			addD("healing_reduction", "Heilung des Gegners reduziert")
			addD("physical_damage_taken", "Physischer Schaden auf dem Ziel")
			addD("bleed_taken", "Blutungsschaden auf dem Ziel")
		}
		if spec == "Furor" {
			addB("melee_crit", "Nahkampfkritische Trefferchance")
		}
		if spec == "Schutz (Tank)" {
			addD("armor_major", "Rüstungsreduktion (stark)")
			addD("attack_power_reduction", "Gegnerische Angriffskraft reduziert")
			addD("attack_speed_slow", "Angriffstempo des Gegners reduziert")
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
