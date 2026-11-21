package character

// artificer_infusions_test.go - the legacy Artificer's infusions in content/legacy-classes: how many are
// known, the roster and its level gates, a level 10 kit, the infused-item limit and Replicate Magic Item.

import (
	"slices"
	"strings"
	"testing"
)

const infusionPick = "artificer_legacy_infuse_item"

func infusionsPending(sh Sheet) int {
	n := 0
	for _, p := range sh.PendingChoices {
		if p.ChoiceID == "infusions" {
			n += p.Remaining
		}
	}
	return n
}

func TestArtificerInfusionCounts(t *testing.T) {
	lib := loadArtificerLib(t)
	for level, want := range map[int]int{1: 0, 2: 4, 5: 4, 6: 6, 10: 8, 14: 10, 18: 12, 20: 12} {
		if got := infusionsPending(mustCompute(t, artificerAt(level, ""), lib, Ruleset{})); got != want {
			t.Errorf("level %d: %d infusions to pick, want %d", level, got, want)
		}
	}
}

func TestArtificerInfusionRoster(t *testing.T) {
	lib := loadArtificerLib(t)
	opts, err := ChoiceOptions(artificerAt(2, ""), lib, Ruleset{}, infusionPick, "infusions")
	if err != nil {
		t.Fatal(err)
	}
	if len(opts) != 16 {
		t.Errorf("%d infusions offered, want 16: %+v", len(opts), opts)
	}
	if o := optionFor(t, opts, "artificer_legacy_infusion_enhanced_defense"); !o.Eligible {
		t.Errorf("enhanced defense at level 2: %+v", o)
	}
	if o := optionFor(t, opts, "artificer_legacy_infusion_resistant_armor"); o.Eligible || o.Reason != "Artificer level 6+" {
		t.Errorf("resistant armor at level 2: %+v", o)
	}
	if o := optionFor(t, opts, "artificer_legacy_infusion_arcane_propulsion_armor"); o.Eligible || o.Reason != "Artificer level 14+" {
		t.Errorf("arcane propulsion armor at level 2: %+v", o)
	}
}

// knowing builds the infusion picks for a level 10 artificer: four at level 2, two at 6, two at 10.
func knowing(ids ...string) []Selection {
	full := func(ids []string) []string {
		out := []string{}
		for _, id := range ids {
			out = append(out, "artificer_legacy_infusion_"+id)
		}
		return out
	}
	sel := []Selection{{FeatureID: infusionPick, ChoiceID: "infusions", Picked: full(ids[:min(4, len(ids))])}}
	if len(ids) > 4 {
		sel = append(sel, Selection{FeatureID: "artificer_legacy_infusions_6", ChoiceID: "infusions", Picked: full(ids[4:min(6, len(ids))])})
	}
	if len(ids) > 6 {
		sel = append(sel, Selection{FeatureID: "artificer_legacy_infusions_10", ChoiceID: "infusions", Picked: full(ids[6:])})
	}
	return sel
}

func TestArtificerInfusedKit(t *testing.T) {
	lib := loadArtificerLib(t)
	known := knowing("enhanced_defense", "enhanced_weapon", "enhanced_arcane_focus", "homunculus_servant",
		"resistant_armor", "helm_of_awareness", "replicate_magic_item", "repeating_shot")
	armour := worn("scale_mail", "infusion:resistant_armor:fire")
	armour.Attuned = true
	kit := func(tagged bool) Character {
		tags := func(t string) []string {
			if tagged {
				return []string{t}
			}
			return nil
		}
		c := artificerAt(10, "", known...)
		c.Inventory = []InventoryItem{
			armour,
			worn("shield", tags("infusion:enhanced_defense")...),
			worn("longsword", tags("infusion:enhanced_weapon")...),
			{ItemID: "gem_100gp", Quantity: 1, Tags: tags("infusion:homunculus_servant")},
		}
		c.Pets = []Pet{{ID: "h", CreatureID: "homunculus_servant_legacy", SourceID: "artificer_legacy_infusion_homunculus_servant", Status: PetActive, CurrentHP: 14}}
		return c
	}
	sh := mustCompute(t, kit(true), lib, Ruleset{})
	plain := mustCompute(t, kit(false), lib, Ruleset{})
	noContentWarnings(t, sh)
	if sh.AC != plain.AC+2 {
		t.Errorf("AC %d, want %d (+2 from Enhanced Defense at level 10)", sh.AC, plain.AC+2)
	}
	if !slices.Contains(sh.Resistances, DamageType("fire")) {
		t.Errorf("resistances = %v", sh.Resistances)
	}
	if got, base := taggedAttack(t, sh, "Longsword (Enhanced Weapon)"), taggedAttack(t, plain, "Longsword"); got.ToHit != base.ToHit+2 {
		t.Errorf("longsword to hit %d, want %d", got.ToHit, base.ToHit+2)
	}
	p := petOf(t, sh, "h")
	if p.MaxHP != 14 { // 1 + Int 3 + artificer level 10
		t.Errorf("homunculus max HP %d, want 14", p.MaxHP)
	}
	if hasWarning(sh, WarnInfusionOverLimit) {
		t.Error("4 infusions at level 10 are within the limit of 4")
	}
}

func TestArtificerInfusionLimitBoundary(t *testing.T) {
	lib := loadArtificerLib(t)
	three := func(level int) Character {
		c := artificerAt(level, "", knowing("enhanced_defense", "enhanced_weapon", "returning_weapon", "mind_sharpener")...)
		c.Inventory = []InventoryItem{
			worn("shield", "infusion:enhanced_defense"),
			worn("longsword", "infusion:enhanced_weapon"),
			worn("javelin", "infusion:returning_weapon"),
		}
		return c
	}
	if sh := mustCompute(t, three(5), lib, Ruleset{}); !hasWarning(sh, WarnInfusionOverLimit) {
		t.Errorf("3 infused items at level 5: %+v", sh.Warnings)
	}
	if sh := mustCompute(t, three(6), lib, Ruleset{}); hasWarning(sh, WarnInfusionOverLimit) {
		t.Errorf("3 infused items at level 6: %+v", sh.Warnings)
	}
}

func TestArtificerReplicate(t *testing.T) {
	lib := loadArtificerLib(t)
	sel := append(knowing("replicate_magic_item", "enhanced_defense", "enhanced_weapon", "mind_sharpener"),
		Selection{FeatureID: "artificer_legacy_infusion_replicate_magic_item@" + infusionPick + ":infusions", ChoiceID: "item", Picked: []string{"cloak_of_protection"}})
	c := artificerAt(10, "", sel...)
	cloak := worn("cloak_of_protection", "infusion:replicate_magic_item")
	cloak.Attuned = true
	c.Inventory = []InventoryItem{cloak}
	without := artificerAt(10, "", sel...)
	sh, base := mustCompute(t, c, lib, Ruleset{}), mustCompute(t, without, lib, Ruleset{})
	for _, w := range sh.Warnings {
		if strings.HasPrefix(string(w.Code), "infusion_") || w.Code == WarnNotInPool {
			t.Errorf("unexpected %s: %s", w.Code, w.Message)
		}
	}
	if sh.Abilities[Wis].SaveBonus != base.Abilities[Wis].SaveBonus+1 {
		t.Errorf("Wis save %d, want %d with the cloak", sh.Abilities[Wis].SaveBonus, base.Abilities[Wis].SaveBonus+1)
	}
}
