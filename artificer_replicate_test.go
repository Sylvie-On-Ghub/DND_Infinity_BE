package character

// artificer_replicate_test.go - the magic items Replicate Magic Item offers: how many open at each
// artificer level, and that their numbers work on the sheet.

import (
	"slices"
	"strings"
	"testing"
)

const replicatePick = "artificer_legacy_infusion_replicate_magic_item@" + infusionPick + ":infusions"

// replicableEligible counts the items a level N artificer who knows Replicate Magic Item may choose.
func replicableEligible(t *testing.T, lib *ContentLibrary, level int) int {
	t.Helper()
	c := artificerAt(level, "", knowing("replicate_magic_item", "enhanced_defense", "enhanced_weapon", "armor_of_tools")...)
	opts, err := ChoiceOptions(c, lib, Ruleset{}, replicatePick, "item")
	if err != nil {
		t.Fatal(err)
	}
	n := 0
	for _, o := range opts {
		it, err := lib.Item(o.OptionID)
		if err != nil || it.Description == "" || it.Rarity == "" {
			t.Errorf("option %q: item %+v (err %v) needs a description and rarity", o.OptionID, it, err)
		}
		if o.Eligible {
			n++
		}
	}
	return n
}

func TestReplicableRoster(t *testing.T) {
	lib := loadArtificerLib(t)
	for level, want := range map[int]int{2: 8, 6: 16, 10: 37, 14: 50} {
		if got := replicableEligible(t, lib, level); got != want {
			t.Errorf("level %d: %d replicable items, want %d", level, got, want)
		}
	}
}

// wearing is a level 6 artificer with one item worn, attuned if the item needs it.
func wearing(t *testing.T, lib *ContentLibrary, id string) Sheet {
	t.Helper()
	it, err := lib.Item(id)
	if err != nil {
		t.Fatal(err)
	}
	c := artificerAt(6, "")
	inv := worn(id)
	inv.Attuned = it.RequiresAttunement
	c.Inventory = []InventoryItem{inv}
	sh := mustCompute(t, c, lib, Ruleset{})
	noContentWarnings(t, sh)
	return sh
}

func TestReplicableItemNumbers(t *testing.T) {
	lib := loadArtificerLib(t)
	bare := mustCompute(t, artificerAt(6, ""), lib, Ruleset{})

	if got := darkvision(wearing(t, lib, "goggles_of_night")); got != 60 {
		t.Errorf("goggles on a human: darkvision %d, want 60", got)
	}
	dwarf := artificerAt(6, "")
	dwarf.RaceID = "dwarf"
	dwarf.Inventory = []InventoryItem{worn("goggles_of_night")}
	if got := darkvision(mustCompute(t, dwarf, lib, Ruleset{})); got != 180 {
		t.Errorf("goggles on a dwarf: darkvision %d, want 180", got)
	}
	if got, want := wearing(t, lib, "gloves_of_thievery").Skills["sleight_of_hand"].Bonus, bare.Skills["sleight_of_hand"].Bonus+5; got != want {
		t.Errorf("sleight of hand %d, want %d", got, want)
	}
	if got := wearing(t, lib, "cloak_of_the_manta_ray").Speeds[SpeedSwim]; got != 60 {
		t.Errorf("swim speed %d, want 60", got)
	}
	wand := wearing(t, lib, "wand_of_magic_detection")
	src := slices.IndexFunc(wand.Spellcasting, func(s SpellSourceView) bool { return s.ID == "item:wand_of_magic_detection" })
	if src < 0 || !slices.ContainsFunc(wand.Spellcasting[src].Spells, func(s SpellView) bool { return s.ID == "detect_magic" }) {
		t.Errorf("no detect_magic from the wand: %+v", wand.Spellcasting)
	}
	if !slices.ContainsFunc(wand.Resources, func(r ResourceView) bool { return strings.HasPrefix(r.Name, "Wand of Magic Detection") && r.Max == 3 }) {
		t.Errorf("no 3-charge wand resource: %+v", wand.Resources)
	}
	for _, id := range []string{"alchemy_jug", "cap_of_water_breathing", "rope_of_climbing", "sending_stones", "wand_of_secrets",
		"boots_of_elvenkind", "cloak_of_elvenkind", "eyes_of_charming", "lantern_of_revealing", "pipes_of_haunting", "ring_of_water_walking"} {
		wearing(t, lib, id)
	}
}

func TestReplicableHigherItemNumbers(t *testing.T) {
	lib := loadArtificerLib(t)
	bare := mustCompute(t, artificerAt(6, ""), lib, Ruleset{})
	with := func(inv ...InventoryItem) Sheet {
		c := artificerAt(6, "")
		c.Inventory = inv
		return mustCompute(t, c, lib, Ruleset{})
	}
	if got := wearing(t, lib, "bracers_of_defense").AC; got != bare.AC+2 {
		t.Errorf("bracers unarmoured: AC %d, want %d", got, bare.AC+2)
	}
	bracers := attuned(worn("bracers_of_defense"))
	for name, inv := range map[string][]InventoryItem{
		"in scale mail": {bracers, worn("scale_mail")},
		"with a shield": {bracers, worn("shield")},
		"unattuned":     {worn("bracers_of_defense")},
	} {
		plain := with(inv[1:]...)
		if len(inv) == 1 {
			plain = bare
		}
		if got := with(inv...).AC; got != plain.AC {
			t.Errorf("bracers %s: AC %d, want %d", name, got, plain.AC)
		}
	}
	if got := wearing(t, lib, "headband_of_intellect").Abilities[Int].Score; got != 19 {
		t.Errorf("headband: Int %d, want 19", got)
	}
	if got := wearing(t, lib, "belt_of_hill_giant_strength").Abilities[Str].Score; got != 21 {
		t.Errorf("belt: Str %d, want 21", got)
	}
	strong := artificerAt(6, "")
	strong.Abilities[Str] = AbilityScore{Score: 20}
	strong.Inventory = []InventoryItem{attuned(worn("gauntlets_of_ogre_power"))}
	if got := mustCompute(t, strong, lib, Ruleset{}).Abilities[Str].Score; got != 20 {
		t.Errorf("gauntlets on Str 20: Str %d, want 20", got)
	}
	if !slices.Contains(wearing(t, lib, "brooch_of_shielding").Resistances, DamageType("force")) {
		t.Error("brooch of shielding gives force resistance")
	}
	for _, id := range []string{"boots_of_striding_and_springing", "boots_of_the_winterlands", "bracers_of_archery", "eyes_of_the_eagle",
		"gloves_of_missile_snaring", "gloves_of_swimming_and_climbing", "hat_of_disguise", "helm_of_telepathy", "medallion_of_thoughts",
		"necklace_of_adaptation", "periapt_of_wound_closure", "pipes_of_the_sewers", "quiver_of_ehlonna", "ring_of_jumping",
		"ring_of_mind_shielding", "slippers_of_spider_climbing", "winged_boots", "arcane_propulsion_arm", "boots_of_levitation",
		"boots_of_speed", "cloak_of_the_bat", "dimensional_shackles", "gem_of_seeing", "horn_of_blasting", "ring_of_free_action", "ring_of_the_ram"} {
		wearing(t, lib, id)
	}
}

// The same items bought rather than replicated work too, with no infusion warnings.
func TestReplicableItemsBought(t *testing.T) {
	lib := loadArtificerLib(t)
	c := artificerAt(1, "")
	c.Inventory = []InventoryItem{attuned(worn("headband_of_intellect"))}
	sh := mustCompute(t, c, lib, Ruleset{})
	if sh.Abilities[Int].Score != 19 {
		t.Errorf("Int %d, want 19", sh.Abilities[Int].Score)
	}
	for _, w := range sh.Warnings {
		if strings.HasPrefix(string(w.Code), "infusion_") {
			t.Errorf("unexpected %s: %s", w.Code, w.Message)
		}
	}
}

// Items that state a DC use it; the rest need no casting numbers, so a fighter can use them without warnings.
func TestReplicableSpellItems(t *testing.T) {
	lib := loadArtificerLib(t)
	for _, id := range []string{"eyes_of_charming", "helm_of_telepathy", "medallion_of_thoughts"} {
		sh := wearing(t, lib, id)
		if i := slices.IndexFunc(sh.Spellcasting, func(s SpellSourceView) bool { return s.ID == "item:"+id }); i < 0 || sh.Spellcasting[i].SaveDC != 13 {
			t.Errorf("%s: want a DC 13 source, got %+v", id, sh.Spellcasting)
		}
	}
	fighter := artificerAt(6, "")
	fighter.Classes = []ClassLevel{{ClassID: "fighter", Level: 6}}
	for _, id := range []string{"eyes_of_charming", "helm_of_telepathy", "medallion_of_thoughts", "sending_stones",
		"wand_of_magic_detection", "hat_of_disguise", "ring_of_jumping", "boots_of_levitation"} {
		fighter.Inventory = append(fighter.Inventory, attuned(worn(id)))
	}
	if sh := mustCompute(t, fighter, lib, Ruleset{}); hasWarning(sh, WarnNoCastingAbility) {
		t.Errorf("a fighter with spell items: %+v", sh.Warnings)
	}
}
