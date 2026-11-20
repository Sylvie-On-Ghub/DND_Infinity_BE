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
	for level, want := range map[int]int{2: 8, 6: 16} {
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
