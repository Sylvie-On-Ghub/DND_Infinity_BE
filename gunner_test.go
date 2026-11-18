package character

// gunner_test.go - the Gunner feat, adapted to the 2024 feats: two checked prerequisites, a fixed Dex
// increase, firearm proficiency and reminder notes for the rules the engine doesn't model.

import (
	"slices"
	"strings"
	"testing"
)

func TestGunnerEligibility(t *testing.T) {
	lib := loadElfLib(t)
	eligible := func(c Character) EligibleOption {
		t.Helper()
		opts, err := ChoiceOptions(c, lib, Ruleset{}, "fighter_asi_4", "feat")
		if err != nil {
			t.Fatal(err)
		}
		i := slices.IndexFunc(opts, func(o EligibleOption) bool { return o.OptionID == "gunner" })
		if i < 0 {
			t.Fatalf("gunner not offered: %+v", opts)
		}
		return opts[i]
	}

	if o := eligible(fighterAt(4)); !o.Eligible {
		t.Errorf("level 4 with Dex 14 should qualify: %+v", o)
	}
	if o := eligible(fighterAt(3)); o.Eligible || o.Reason != "Level 4+" {
		t.Errorf("level 3 = %+v, want ineligible for Level 4+", o)
	}
	lowDex := fighterAt(4)
	lowDex.Abilities[Dex] = AbilityScore{Score: 12}
	if o := eligible(lowDex); o.Eligible || o.Reason != "Dexterity 13+" {
		t.Errorf("Dex 12 = %+v, want ineligible for Dexterity 13+", o)
	}

	// Taken anyway: checked after the feat's own +1 Dex, so Dex 11 stays short.
	lowDex.Abilities[Dex] = AbilityScore{Score: 11}
	lowDex.Selections = []Selection{{FeatureID: "fighter_asi_4", ChoiceID: "feat", Picked: []string{"gunner"}}}
	if sh := mustCompute(t, lowDex, lib, Ruleset{}); !hasWarning(sh, WarnPrereqUnmet) {
		t.Errorf("Dex 11 gunner should warn prereq_unmet: %+v", sh.Warnings)
	}
}

func TestGunner(t *testing.T) {
	lib := loadElfLib(t)
	c := fighterAt(4, Selection{FeatureID: "fighter_asi_4", ChoiceID: "feat", Picked: []string{"gunner"}})
	sh := mustCompute(t, c, lib, Ruleset{})
	noContentWarnings(t, sh)
	if sh.Abilities[Dex].Score != 15 {
		t.Errorf("Dex %d, want 15", sh.Abilities[Dex].Score)
	}
	notes := 0
	for _, n := range sh.Notes {
		if n.Kind == ModNote && strings.HasPrefix(n.Note, "Gunner:") {
			notes++
		}
	}
	if notes != 2 {
		t.Errorf("%d Gunner notes, want 2: %+v", notes, sh.Notes)
	}
}

// A wizard has no martial proficiency, so the firearms can only come from the feat.
func TestGunnerGrantsFirearms(t *testing.T) {
	lib := loadElfLib(t)
	without := mustCompute(t, wizardAt(4, ""), lib, Ruleset{})
	with := mustCompute(t, wizardAt(4, "", Selection{FeatureID: "wizard_asi_4", ChoiceID: "feat", Picked: []string{"gunner"}}), lib, Ruleset{})
	for _, w := range []string{"musket", "pistol"} {
		if slices.Contains(without.WeaponProfs, w) {
			t.Errorf("wizard without Gunner is proficient with %s: %v", w, without.WeaponProfs)
		}
		if !slices.Contains(with.WeaponProfs, w) {
			t.Errorf("wizard with Gunner lacks %s: %v", w, with.WeaponProfs)
		}
	}
}
