package character

// artificer_test.go - tests for the Artificer (Legacy) base class in content/legacy-classes. Its spell
// list shares spells with the other packs, so they all load. Skips itself if the packs aren't there.

import (
	"slices"
	"strings"
	"testing"
)

func loadArtificerLib(t *testing.T) *ContentLibrary {
	t.Helper()
	return loadPaladinLib(t) // the same four packs
}

// artificerAt is a level N artificer with Int 16 (+3), Dex 14 and Con 14.
func artificerAt(level int, sub string, sel ...Selection) Character {
	return Character{
		ID: "a", Name: "Artificer", RaceID: "human",
		Abilities:  map[Ability]AbilityScore{Str: {Score: 10}, Dex: {Score: 14}, Con: {Score: 14}, Int: {Score: 16}, Wis: {Score: 10}, Cha: {Score: 10}},
		Classes:    []ClassLevel{{ClassID: "artificer_legacy", SubclassID: sub, Level: level}},
		Selections: sel,
	}
}

func TestArtificerBasics(t *testing.T) {
	lib := loadArtificerLib(t)
	class, err := lib.Class("artificer_legacy")
	if err != nil || class.Name != "Artificer (Legacy)" {
		t.Errorf("class = %+v (err %v)", class, err)
	}
	sh := mustCompute(t, artificerAt(1, ""), lib, Ruleset{})
	noContentWarnings(t, sh)
	for _, a := range allAbilities {
		if want := a == Con || a == Int; sh.Abilities[a].SaveProf != want {
			t.Errorf("%s save proficiency = %v, want %v", a, sh.Abilities[a].SaveProf, want)
		}
	}
	for _, a := range []string{"light", "medium", "shield"} {
		if !slices.Contains(sh.ArmourProfs, a) {
			t.Errorf("armour proficiencies = %v, missing %s", sh.ArmourProfs, a)
		}
	}
	if slices.Contains(sh.ArmourProfs, "heavy") || !slices.Equal(sh.WeaponProfs, []string{"simple"}) {
		t.Errorf("armour %v, weapons %v", sh.ArmourProfs, sh.WeaponProfs)
	}
	for _, tool := range []string{"thieves_tools", "tinkers_tools"} {
		if sh.Tools[tool].Level != ProfTrained {
			t.Errorf("%s = %+v, want trained", tool, sh.Tools[tool])
		}
	}
	if opts, err := ChoiceOptions(artificerAt(1, ""), lib, Ruleset{}, "class:artificer_legacy:start", "skills"); err != nil || len(opts) != 7 {
		t.Errorf("skill options = %+v (err %v)", opts, err)
	}
	if opts, err := ChoiceOptions(artificerAt(1, ""), lib, Ruleset{}, "class:artificer_legacy:start", "artisan_tool"); err != nil || len(opts) == 0 {
		t.Errorf("artisan tool options = %+v (err %v)", opts, err)
	}
	if _, ok := findFeature(sh, "artificer_legacy_starting_equipment"); !ok {
		t.Error("a first-class artificer should see the starting equipment")
	}
}

func artificerSource(t *testing.T, sh Sheet) SpellSourceView {
	t.Helper()
	return paladinSource(t, sh)
}

// The slot column of the class table, level by level, with the cantrip and prepared counts.
func TestArtificerTable(t *testing.T) {
	lib := loadArtificerLib(t)
	want := [][]int{
		{2}, {2}, {3}, {3}, {4, 2}, {4, 2}, {4, 3}, {4, 3}, {4, 3, 2}, {4, 3, 2},
		{4, 3, 3}, {4, 3, 3}, {4, 3, 3, 1}, {4, 3, 3, 1}, {4, 3, 3, 2}, {4, 3, 3, 2},
		{4, 3, 3, 3, 1}, {4, 3, 3, 3, 1}, {4, 3, 3, 3, 2}, {4, 3, 3, 3, 2},
	}
	for i, slots := range want {
		level := i + 1
		sh := mustCompute(t, artificerAt(level, ""), lib, Ruleset{})
		got := []int{}
		for _, s := range sh.SpellSlots {
			got = append(got, s.Max)
		}
		if !slices.Equal(got, slots) {
			t.Errorf("level %d: slots %v, want %v", level, got, slots)
		}
		src := artificerSource(t, sh)
		if want := 3 + level/2; src.SpellsAllowed != want {
			t.Errorf("level %d: prepares %d, want %d", level, src.SpellsAllowed, want)
		}
		if src.Ability != Int || src.SaveDC != 8+2+(level-1)/4+3 {
			t.Errorf("level %d: source %+v", level, src)
		}
	}
	for level, want := range map[int]int{1: 2, 9: 2, 10: 3, 13: 3, 14: 4, 20: 4} {
		if got := artificerSource(t, mustCompute(t, artificerAt(level, ""), lib, Ruleset{})).CantripsAllowed; got != want {
			t.Errorf("level %d: %d cantrips, want %d", level, got, want)
		}
	}
}

func TestArtificerSpellsLoad(t *testing.T) {
	lib := loadArtificerLib(t)
	list, err := lib.SpellList("artificer_legacy")
	if err != nil || len(list.SpellIDs) != 95 {
		t.Fatalf("spell list has %d spells (err %v), want 95", len(list.SpellIDs), err)
	}
	for _, id := range list.SpellIDs {
		if _, err := lib.Spell(id); err != nil {
			t.Errorf("list spell %q: %v", id, err)
		}
	}
	for _, is := range lib.Issues() {
		if strings.Contains(is.String(), "artificer_legacy") {
			t.Errorf("artificer content issue: %v", is)
		}
	}
	for id, level := range map[string]int{"tashas_caustic_brew": 1, "catnap": 3, "booming_blade": 0, "summon_construct": 4, "passwall": 5} {
		if s, err := lib.Spell(id); err != nil || s.Level != level {
			t.Errorf("%s = level %d (err %v), want %d", id, s.Level, err, level)
		}
	}
}

func TestArtificerFeatures(t *testing.T) {
	lib := loadArtificerLib(t)
	gained := map[string]int{
		"artificer_legacy_magical_tinkering": 1, "artificer_legacy_spellcasting": 1, "artificer_legacy_firearm_proficiency": 1,
		"artificer_legacy_infuse_item": 2, "artificer_legacy_the_right_tool_for_the_job": 3, "artificer_legacy_asi_4": 4,
		"artificer_legacy_tool_expertise": 6, "artificer_legacy_flash_of_genius": 7, "artificer_legacy_asi_8": 8,
		"artificer_legacy_magic_item_adept": 10, "artificer_legacy_spell_storing_item": 11, "artificer_legacy_asi_12": 12,
		"artificer_legacy_magic_item_savant": 14, "artificer_legacy_asi_16": 16, "artificer_legacy_magic_item_master": 18,
		"artificer_legacy_asi_19": 19, "artificer_legacy_soul_of_artifice": 20,
	}
	for level := 1; level <= 20; level++ {
		sh := mustCompute(t, artificerAt(level, ""), lib, Ruleset{})
		noContentWarnings(t, sh)
		for id, at := range gained {
			if _, ok := findFeature(sh, id); ok != (level >= at) {
				t.Errorf("level %d: has %s = %v, but it is gained at %d", level, id, ok, at)
			}
		}
	}

	if got := mustCompute(t, artificerAt(5, ""), lib, Ruleset{}).Tools["thieves_tools"]; got.Level != ProfTrained {
		t.Errorf("level 5 thieves' tools = %+v, want trained", got)
	}
	if got := mustCompute(t, artificerAt(6, ""), lib, Ruleset{}).Tools["thieves_tools"]; got.Level != ProfExpert || got.ProfBonus != 6 {
		t.Errorf("level 6 thieves' tools = %+v, want expert +6", got)
	}

	if r, ok := findResource(mustCompute(t, artificerAt(7, ""), lib, Ruleset{}), "artificer_legacy_flash_of_genius"); !ok || r.Max != 3 || r.Recharge != RechargeLongRest {
		t.Errorf("Flash of Genius = %+v", r)
	}

	for level, want := range map[int]int{9: 3, 10: 4, 14: 5, 18: 6} {
		if got := mustCompute(t, artificerAt(level, ""), lib, Ruleset{}).Attunement.Max; got != want {
			t.Errorf("level %d: attunement max %d, want %d", level, got, want)
		}
	}

	if r, ok := findResource(mustCompute(t, artificerAt(11, ""), lib, Ruleset{}), "artificer_legacy_spell_storing_item"); !ok || r.Max != 6 || r.Recharge != RechargeLongRest {
		t.Errorf("Spell-Storing Item = %+v", r)
	}
	opts, err := ChoiceOptions(artificerAt(11, ""), lib, Ruleset{}, "artificer_legacy_spell_storing_item", "stored_spell")
	if err != nil {
		t.Fatal(err)
	}
	offered := func(id string) bool {
		return slices.ContainsFunc(opts, func(o EligibleOption) bool { return o.OptionID == id })
	}
	if !offered("web") || !offered("faerie_fire") || offered("fly") || offered("magic_weapon") { // Magic Weapon is a bonus action
		t.Errorf("stored spell options = %+v", opts)
	}

	// Soul of Artifice: +1 to every save per attuned item. PB is 6 at both 19 and 20.
	attuned := func(level int) Character {
		c := artificerAt(level, "")
		c.Inventory = []InventoryItem{
			{ItemID: "cloak_of_protection", Quantity: 1, Attuned: true},
			{ItemID: "ring_of_protection", Quantity: 1, Attuned: true},
		}
		return c
	}
	at19 := mustCompute(t, attuned(19), lib, Ruleset{})
	at20 := mustCompute(t, attuned(20), lib, Ruleset{})
	for _, a := range allAbilities {
		if got, want := at20.Abilities[a].SaveBonus, at19.Abilities[a].SaveBonus+2; got != want {
			t.Errorf("level 20 %s save = %d, want %d", a, got, want)
		}
	}
}

func TestArtificerLowInt(t *testing.T) {
	lib := loadArtificerLib(t)
	low := func(level int) Sheet {
		c := artificerAt(level, "")
		c.Abilities[Int] = AbilityScore{Score: 8}
		return mustCompute(t, c, lib, Ruleset{})
	}
	sh := low(11)
	if got := artificerSource(t, sh).SpellsAllowed; got != 4 {
		t.Errorf("level 11 Int 8 prepares %d, want 4", got)
	}
	if r, _ := findResource(sh, "artificer_legacy_flash_of_genius"); r.Max != 1 {
		t.Errorf("Flash of Genius at Int 8 = %d, want 1", r.Max)
	}
	if r, _ := findResource(sh, "artificer_legacy_spell_storing_item"); r.Max != 2 {
		t.Errorf("Spell-Storing Item at Int 8 = %d, want 2", r.Max)
	}
	if got := artificerSource(t, low(1)).SpellsAllowed; got != 1 {
		t.Errorf("level 1 Int 8 prepares %d, want the minimum 1", got)
	}
}

// The round-up applies to the artificer's own levels only: 3 artificer levels give 2.
func TestArtificerMulticlassCasterLevel(t *testing.T) {
	lib := loadArtificerLib(t)
	c := artificerAt(3, "")
	c.Classes = append(c.Classes, ClassLevel{ClassID: "wizard", Level: 3})
	if got := mustCompute(t, c, lib, Ruleset{}).CasterLevel; got != 5 {
		t.Errorf("artificer 3 / wizard 3 caster level = %d, want 5", got)
	}
}

// Tasha's gives both the two simple weapons and the crossbow; only the armour is a choice.
func TestArtificerStartingEquipment(t *testing.T) {
	lib := loadArtificerLib(t)
	f, err := lib.Feature("artificer_legacy_starting_equipment")
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(f.Description, "(b) a light crossbow") || !strings.Contains(f.Description, "a light crossbow and 20 bolts") ||
		!strings.Contains(f.Description, "(a) studded leather armour or (b) scale mail") {
		t.Errorf("starting equipment = %q", f.Description)
	}
}
