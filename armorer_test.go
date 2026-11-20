package character

// armorer_test.go - the Armorer specialist of the legacy Artificer: its spells, the Guardian and
// Infiltrator models, Extra Attack, Armor Modifications and Perfected Armor.

import (
	"slices"
	"strings"
	"testing"
)

// armorerAt is artificerAt with the Armorer specialist and the given armour model.
func armorerAt(level int, model string, sel ...Selection) Character {
	sel = append([]Selection{{FeatureID: "armorer_legacy_armor_model", ChoiceID: "model", Picked: []string{model}}}, sel...)
	return artificerAt(level, "armorer", sel...)
}

func perfected(model string) Selection {
	return Selection{FeatureID: "armorer_legacy_perfected_armor", ChoiceID: "model", Picked: []string{model}}
}

func grantedSpell(t *testing.T, sh Sheet, id string) bool {
	t.Helper()
	return slices.ContainsFunc(artificerSource(t, sh).Spells, func(s SpellView) bool { return s.ID == id && s.Granted })
}

func TestArmorerBasics(t *testing.T) {
	lib := loadArtificerLib(t)
	sh := mustCompute(t, armorerAt(3, "guardian"), lib, Ruleset{})
	noContentWarnings(t, sh)
	if !slices.Contains(sh.ArmourProfs, "heavy") || sh.Tools["smiths_tools"].Level != ProfTrained {
		t.Errorf("armour %v, smith's tools %+v", sh.ArmourProfs, sh.Tools["smiths_tools"])
	}
	for _, id := range []string{"magic_missile", "thunderwave"} {
		if !grantedSpell(t, sh, id) {
			t.Errorf("%s should be always prepared at level 3", id)
		}
	}
	if grantedSpell(t, sh, "mirror_image") {
		t.Error("mirror_image is a level 5 spell")
	}
	if !grantedSpell(t, mustCompute(t, armorerAt(5, "guardian"), lib, Ruleset{}), "mirror_image") {
		t.Error("mirror_image at level 5")
	}
	if grantedSpell(t, mustCompute(t, armorerAt(16, "guardian"), lib, Ruleset{}), "wall_of_force") ||
		!grantedSpell(t, mustCompute(t, armorerAt(17, "guardian"), lib, Ruleset{}), "wall_of_force") {
		t.Error("wall_of_force arrives at level 17")
	}
}

func TestArmorerGuardian(t *testing.T) {
	lib := loadArtificerLib(t)
	sh := mustCompute(t, armorerAt(3, "guardian"), lib, Ruleset{})
	a, ok := findAttack(sh, "Thunder Gauntlets")
	if !ok || a.ToHit != 5 || a.DamageDice != "1d8" || a.DamageBonus != 3 || a.DamageType != "thunder" || !a.Proficient || a.Ability != Int {
		t.Errorf("Thunder Gauntlets = %+v (found %v), want +5, 1d8+3 thunder with Int", a, ok)
	}
	if _, ok := findAttack(sh, "Lightning Launcher"); ok {
		t.Error("a guardian has no Lightning Launcher")
	}
	for level, want := range map[int]int{3: 2, 13: 5} {
		if r, ok := findResource(mustCompute(t, armorerAt(level, "guardian"), lib, Ruleset{}), "armorer_legacy_guardian"); !ok || r.Max != want {
			t.Errorf("level %d Defensive Field = %+v, want %d", level, r, want)
		}
	}
}

func TestArmorerInfiltrator(t *testing.T) {
	lib := loadArtificerLib(t)
	leather := armorerAt(3, "infiltrator")
	leather.Inventory = []InventoryItem{worn("leather_armor")} // no Stealth disadvantage of its own
	sh := mustCompute(t, leather, lib, Ruleset{})
	noContentWarnings(t, sh)
	a, ok := findAttack(sh, "Lightning Launcher")
	if !ok || a.ToHit != 5 || a.RangeNormal != 90 || a.RangeLong != 300 || a.DamageType != "lightning" {
		t.Errorf("Lightning Launcher = %+v (found %v)", a, ok)
	}
	if got := sh.Speeds[SpeedWalk]; got != 35 {
		t.Errorf("walking speed %d, want 35", got)
	}
	if sk := sh.Skills["stealth"]; !sk.Advantage {
		t.Errorf("stealth = %+v, want advantage", sk)
	}
	c := armorerAt(3, "infiltrator")
	c.Inventory = []InventoryItem{worn("scale_mail")}
	if sk := mustCompute(t, c, lib, Ruleset{}).Skills["stealth"]; sk.Advantage || sk.Disadvantage {
		t.Errorf("stealth in scale mail = %+v, want the two to cancel", sk)
	}
}

func TestArmorerExtraAttack(t *testing.T) {
	lib := loadArtificerLib(t)
	if _, ok := findFeature(mustCompute(t, armorerAt(4, "guardian"), lib, Ruleset{}), "armorer_legacy_extra_attack"); ok {
		t.Error("no Extra Attack at level 4")
	}
	if _, ok := findFeature(mustCompute(t, armorerAt(5, "guardian"), lib, Ruleset{}), "armorer_legacy_extra_attack"); !ok {
		t.Error("Extra Attack at level 5")
	}
}

func TestArmorerArmorModifications(t *testing.T) {
	lib := loadArtificerLib(t)
	known := knowing("enhanced_defense", "enhanced_weapon", "helm_of_awareness", "boots_of_the_winding_path")
	plain := armorerAt(10, "guardian", known...)
	plain.Inventory = []InventoryItem{worn("scale_mail"), worn("longsword")}
	c := armorerAt(10, "guardian", known...)
	c.Inventory = []InventoryItem{
		attuned(worn("scale_mail", "infusion:enhanced_defense", "infusion:helm_of_awareness", "infusion:boots_of_the_winding_path")),
		worn("longsword", "infusion:enhanced_weapon"),
	}
	sh, base := mustCompute(t, c, lib, Ruleset{}), mustCompute(t, plain, lib, Ruleset{})
	noContentWarnings(t, sh)
	if sh.AC != base.AC+2 || !hasInitiativeAdvantage(sh) {
		t.Errorf("AC %d (want %d), initiative advantage %v", sh.AC, base.AC+2, hasInitiativeAdvantage(sh))
	}
	if got, want := taggedAttack(t, sh, "Longsword (Enhanced Weapon)").ToHit, taggedAttack(t, base, "Longsword").ToHit+2; got != want {
		t.Errorf("longsword to hit %d, want %d", got, want)
	}
	if got, want := taggedAttack(t, sh, "Thunder Gauntlets").ToHit, taggedAttack(t, base, "Thunder Gauntlets").ToHit; got != want {
		t.Errorf("gauntlets to hit %d, want %d (no weapon infusion on the armour)", got, want)
	}
}

func TestArmorerWeaponInfusion(t *testing.T) {
	lib := loadArtificerLib(t)
	known := knowing("enhanced_defense", "enhanced_weapon", "helm_of_awareness", "boots_of_the_winding_path")
	plain := armorerAt(10, "guardian", known...)
	plain.Inventory = []InventoryItem{worn("scale_mail")}
	c := armorerAt(10, "guardian", known...)
	c.Inventory = []InventoryItem{worn("scale_mail", "infusion:enhanced_weapon")}
	sh, base := mustCompute(t, c, lib, Ruleset{}), mustCompute(t, plain, lib, Ruleset{})
	noContentWarnings(t, sh)
	if got, want := taggedAttack(t, sh, "Thunder Gauntlets").ToHit, taggedAttack(t, base, "Thunder Gauntlets").ToHit+2; got != want {
		t.Errorf("gauntlets to hit %d, want %d", got, want)
	}
	if sh.AC != base.AC {
		t.Errorf("AC %d, want %d", sh.AC, base.AC)
	}
}

func hasLauncherNote(sh Sheet) bool {
	return slices.ContainsFunc(sh.Notes, func(m Modifier) bool { return strings.HasPrefix(m.Note, "Perfected Armor") })
}

func TestArmorerPerfected(t *testing.T) {
	lib := loadArtificerLib(t)
	if _, ok := findFeature(mustCompute(t, armorerAt(14, "guardian"), lib, Ruleset{}), "armorer_legacy_perfected_armor"); ok {
		t.Error("no Perfected Armor at level 14")
	}
	pending := mustCompute(t, armorerAt(15, "guardian"), lib, Ruleset{})
	if !slices.ContainsFunc(pending.PendingChoices, func(p PendingChoice) bool {
		return p.FeatureID == "armorer_legacy_perfected_armor" && p.ChoiceID == "model"
	}) {
		t.Errorf("level 15 should ask for the Perfected Armor model: %+v", pending.PendingChoices)
	}

	guard := mustCompute(t, armorerAt(15, "guardian", perfected("guardian")), lib, Ruleset{})
	noContentWarnings(t, guard)
	if r, ok := findResource(guard, "armorer_legacy_perfected_guardian"); !ok || r.Max != 5 {
		t.Errorf("Magnetic Pull = %+v (found %v), want 5", r, ok)
	}
	if !slices.ContainsFunc(guard.Actions, func(a Action) bool { return a.Name == "Magnetic Pull" && a.Type == ActionReaction }) {
		t.Errorf("no Magnetic Pull reaction: %+v", guard.Actions)
	}
	if hasLauncherNote(guard) {
		t.Error("a guardian has no Lightning Launcher note")
	}

	inf := mustCompute(t, armorerAt(15, "infiltrator", perfected("infiltrator")), lib, Ruleset{})
	noContentWarnings(t, inf)
	if !hasLauncherNote(inf) {
		t.Errorf("no Perfected Armor note: %+v", inf.Notes)
	}
	if _, ok := findResource(inf, "armorer_legacy_perfected_guardian"); ok {
		t.Error("an infiltrator has no Magnetic Pull")
	}

	if sh := mustCompute(t, armorerAt(15, "guardian", perfected("infiltrator")), lib, Ruleset{}); !hasWarning(sh, WarnPrereqUnmet) {
		t.Errorf("a guardian picking the infiltrator upgrade should warn: %+v", sh.Warnings)
	}
}

// Powered Steps and Dampening Field come from the armour: without it on, neither applies.
func TestArmorerInfiltratorNeedsArmour(t *testing.T) {
	lib := loadArtificerLib(t)
	c := armorerAt(3, "infiltrator")
	c.Inventory = []InventoryItem{{ItemID: "scale_mail", Quantity: 1}}
	sh := mustCompute(t, c, lib, Ruleset{})
	if got := sh.Speeds[SpeedWalk]; got != 30 {
		t.Errorf("walking speed without armour %d, want 30", got)
	}
	if sk := sh.Skills["stealth"]; sk.Advantage {
		t.Errorf("stealth without armour = %+v, want no advantage", sk)
	}
	c.Inventory[0].Equipped = true
	if got := mustCompute(t, c, lib, Ruleset{}).Speeds[SpeedWalk]; got != 35 {
		t.Errorf("walking speed in armour %d, want 35", got)
	}
}
