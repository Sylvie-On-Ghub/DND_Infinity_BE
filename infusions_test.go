package character

// infusions_test.go - artificer infusions on inventory items, with a small in-memory pack: a class "art"
// that knows four infusions at level 1, and the plain items they go on.

import (
	"maps"
	"slices"
	"strings"
	"testing"
)

var infusionPackFiles = map[string]string{
	"classes/art.json": `{"id":"art","name":"Art","hit_die":8,
		"starting_grants":{"weapon_profs":["simple","martial"],"armour_profs":["light","medium","shield"]},
		"levels":[["inf_def","inf_wpn","inf_focus","inf_resist"],["inf_max"],[],[],[],[],[],[],[],[],[],[],[],[],[],[],[],[],[],[]],
		"spellcasting":{"ability":"int","divisor":1,"prep":"known"}}`,
	"classes/fighter.json": `{"id":"fighter","name":"Fighter","hit_die":10,"levels":[[],[],[],[],[],[],[],[],[],[],[],[],[],[],[],[],[],[],[],[]]}`,
	"features/infusions.json": `[
		{"id":"inf_def","name":"Infusion: Enhanced Defense","origin":"class","tags":["artificer_infusion"],
			"infusion":{"id":"enhanced_defense","items":[{"kind":"armour"},{"kind":"shield"}],"bonus":1,"bonus_tiers":[{"min_level":10,"bonus":2}]}},
		{"id":"inf_wpn","name":"Infusion: Enhanced Weapon","origin":"class","tags":["artificer_infusion"],
			"infusion":{"id":"enhanced_weapon","items":[{"kind":"weapon"}],"bonus":1,"bonus_tiers":[{"min_level":10,"bonus":2}]}},
		{"id":"inf_focus","name":"Infusion: Enhanced Arcane Focus","origin":"class","tags":["artificer_infusion"],
			"infusion":{"id":"enhanced_arcane_focus","items":[{"id":"wand"}],"requires_attunement":true,"bonus":1,"bonus_target":"spell.attack",
				"modifiers":[{"target":"spell.attack","kind":"note","note":"Your spell attacks ignore half cover."}]}},
		{"id":"inf_resist","name":"Infusion: Resistant Armor","origin":"class","tags":["artificer_infusion"],
			"infusion":{"id":"resistant_armor","items":[{"kind":"armour"}],"requires_attunement":true,"options":["fire","cold"],
				"modifiers":[{"target":"resist.{option}","kind":"set","value":1}]}},
		{"id":"inf_max","name":"Infused Items","origin":"class",
			"modifiers":[{"target":"infusions.max","kind":"set","value":2}],
			"tiers":[{"min_level":6,"modifiers":[{"target":"infusions.max","kind":"set","value":3}]},
				{"min_level":10,"modifiers":[{"target":"infusions.max","kind":"set","value":4}]}]}]`,
	"items/items.json": `[
		{"id":"shield","name":"Shield","kind":"shield","modifiers":[{"target":"ac","kind":"add","value":2}]},
		{"id":"scale_mail","name":"Scale Mail","kind":"armour","ac_formula":{"id":"scale_mail","name":"Scale Mail","formula":{"base":14,"terms":[{"source":"mod.dex","max":2}]}}},
		{"id":"longsword","name":"Longsword","kind":"weapon","weapon":{"category":"martial","attack":{"damage_dice":"1d8","damage_type":"slashing","range_normal":5}}},
		{"id":"wand","name":"Wand","kind":"other","tags":["arcane_focus"]},
		{"id":"brooch","name":"Brooch","kind":"other","rarity":"uncommon"}]`,
}

func infusionLib(t *testing.T, extra map[string]string) *ContentLibrary {
	t.Helper()
	files := maps.Clone(infusionPackFiles)
	maps.Copy(files, extra)
	lib := mustLoad(t, LoadOptions{}, memPack("p", files))
	if lib.HasErrors() {
		dumpIssues(t, lib)
		t.Fatal("the infusion test pack should load without errors")
	}
	return lib
}

// infChar is an artificer-like "art" character with Int 16 and the given inventory.
func infChar(level int, inv ...InventoryItem) Character {
	c := newChar(level, map[Ability]int{Int: 16})
	c.Classes = []ClassLevel{cls("art", level)}
	c.Inventory = inv
	return c
}

func worn(id string, tags ...string) InventoryItem {
	return InventoryItem{ItemID: id, Quantity: 1, Equipped: true, Tags: tags}
}

func TestInfusionShieldAC(t *testing.T) {
	lib := infusionLib(t, nil)
	sh := mustCompute(t, infChar(2, worn("shield", "infusion:enhanced_defense")), lib, Ruleset{})
	if sh.AC != 13 {
		t.Errorf("AC = %d, want 13 (10 + shield 2 + infusion 1)", sh.AC)
	}
	if len(sh.Inventory) != 1 || sh.Inventory[0].Name != "Shield (Enhanced Defense)" {
		t.Errorf("inventory = %+v", sh.Inventory)
	}
}

func TestInfusionNeedsEquipped(t *testing.T) {
	lib := infusionLib(t, nil)
	if sh := mustCompute(t, infChar(2, InventoryItem{ItemID: "shield", Quantity: 1, Tags: []string{"infusion:enhanced_defense"}}), lib, Ruleset{}); sh.AC != 10 {
		t.Errorf("unequipped infused shield: AC = %d, want 10", sh.AC)
	}
}

func TestInfusionBonusScales(t *testing.T) {
	lib := infusionLib(t, nil)
	gain := func(c Character) int {
		t.Helper()
		c.Inventory = []InventoryItem{worn("longsword"), worn("longsword", "infusion:enhanced_weapon")}
		sh := mustCompute(t, c, lib, Ruleset{})
		plain, magic := taggedAttack(t, sh, "Longsword"), taggedAttack(t, sh, "Longsword (Enhanced Weapon)")
		if magic.DamageBonus-plain.DamageBonus != magic.ToHit-plain.ToHit {
			t.Errorf("hit and damage should rise together: %+v vs %+v", magic, plain)
		}
		return magic.ToHit - plain.ToHit
	}
	if got := gain(infChar(9)); got != 1 {
		t.Errorf("art 9: +%d, want +1", got)
	}
	if got := gain(infChar(10)); got != 2 {
		t.Errorf("art 10: +%d, want +2", got)
	}
	multi := infChar(9)
	multi.Classes = append(multi.Classes, cls("fighter", 5))
	if got := gain(multi); got != 1 {
		t.Errorf("art 9 / fighter 5: +%d, want +1 (the artificer level counts)", got)
	}
}

func classSource(t *testing.T, sh Sheet) SpellSourceView {
	t.Helper()
	for _, s := range sh.Spellcasting {
		if s.Kind == SourceClass {
			return s
		}
	}
	t.Fatalf("no class spell source in %+v", sh.Spellcasting)
	return SpellSourceView{}
}

func TestInfusionAttunement(t *testing.T) {
	lib := infusionLib(t, nil)
	base := classSource(t, mustCompute(t, infChar(2), lib, Ruleset{})).AttackBonus

	unattuned := mustCompute(t, infChar(2, worn("wand", "infusion:enhanced_arcane_focus")), lib, Ruleset{})
	if !hasWarning(unattuned, WarnNotAttuned) {
		t.Errorf("the infused wand needs attunement: %+v", unattuned.Warnings)
	}
	if got := classSource(t, unattuned).AttackBonus; got != base {
		t.Errorf("unattuned spell attack = %d, want %d", got, base)
	}

	wand := worn("wand", "infusion:enhanced_arcane_focus")
	wand.Attuned = true
	attuned := mustCompute(t, infChar(2, wand), lib, Ruleset{})
	if got := classSource(t, attuned).AttackBonus; got != base+1 {
		t.Errorf("attuned spell attack = %d, want %d", got, base+1)
	}
	if !slices.ContainsFunc(attuned.Notes, func(m Modifier) bool { return strings.Contains(m.Note, "half cover") }) {
		t.Errorf("the focus's note is missing: %+v", attuned.Notes)
	}
}

func TestInfusionOption(t *testing.T) {
	lib := infusionLib(t, nil)
	armour := worn("scale_mail", "infusion:resistant_armor:fire")
	armour.Attuned = true
	sh := mustCompute(t, infChar(6, armour), lib, Ruleset{})
	if !slices.Contains(sh.Resistances, DamageType("fire")) || slices.Contains(sh.Resistances, DamageType("cold")) {
		t.Errorf("resistances = %v, want fire only", sh.Resistances)
	}
}

func TestInfusionUnknown(t *testing.T) {
	lib := infusionLib(t, nil)
	c := infChar(2, worn("shield", "infusion:enhanced_defense"))
	c.Classes = []ClassLevel{cls("fighter", 2)}
	if sh := mustCompute(t, c, lib, Ruleset{}); sh.AC != 12 {
		t.Errorf("an unknown infusion gave AC %d, want 12", sh.AC)
	}
}

func TestInfusionLoaderChecks(t *testing.T) {
	for name, feats := range map[string]string{
		"duplicate id": `[{"id":"a","name":"A","origin":"class","infusion":{"id":"same","items":[{"kind":"weapon"}]}},
			{"id":"b","name":"B","origin":"class","infusion":{"id":"same","items":[{"kind":"weapon"}]}}]`,
		"no items": `[{"id":"a","name":"A","origin":"class","infusion":{"id":"lonely"}}]`,
	} {
		_, err := LoadPacks(LoadOptions{Strict: true}, memPack("p", map[string]string{"features/f.json": feats}))
		if err == nil {
			t.Errorf("%s: want a load error", name)
		}
	}
}

var infusionCodes = []WarningCode{WarnInfusionUnknown, WarnInfusionBadItem, WarnInfusionDuplicate, WarnInfusionOverLimit, WarnInfusionBadOption}

func TestInfusionWarningsUnknown(t *testing.T) {
	lib := infusionLib(t, nil)
	c := infChar(2, worn("shield", "infusion:enhanced_defense"))
	c.Classes = []ClassLevel{cls("fighter", 2)}
	if sh := mustCompute(t, c, lib, Ruleset{}); !hasWarning(sh, WarnInfusionUnknown) {
		t.Errorf("want infusion_unknown: %+v", sh.Warnings)
	}
	if sh := mustCompute(t, infChar(2, worn("shield", "infusion:nonsense")), lib, Ruleset{}); !hasWarning(sh, WarnInfusionUnknown) {
		t.Errorf("want infusion_unknown for an infusion that doesn't exist: %+v", sh.Warnings)
	}
}

func TestInfusionWarningsBadItem(t *testing.T) {
	lib := infusionLib(t, nil)
	if sh := mustCompute(t, infChar(2, worn("longsword", "infusion:enhanced_defense")), lib, Ruleset{}); !hasWarning(sh, WarnInfusionBadItem) {
		t.Errorf("want infusion_bad_item: %+v", sh.Warnings)
	}
}

func TestInfusionOnMagicItem(t *testing.T) {
	lib := infusionLib(t, nil)
	sh := mustCompute(t, infChar(2, worn("shield", "+1", "infusion:enhanced_defense")), lib, Ruleset{})
	if !hasWarning(sh, WarnInfusionBadItem) {
		t.Errorf("a +1 shield is already magic: %+v", sh.Warnings)
	}
	if sh.AC != 14 {
		t.Errorf("AC = %d, want 14: both bonuses still apply", sh.AC)
	}
	extra := map[string]string{"features/more.json": `[{"id":"inf_any","name":"Infusion: Any","origin":"class","infusion":{"id":"any","items":[{}]}}]`}
	lib = infusionLib(t, extra)
	c := infChar(2, worn("brooch", "infusion:any"))
	c.FeatureIDs = []string{"inf_any"}
	if sh := mustCompute(t, c, lib, Ruleset{}); !hasWarning(sh, WarnInfusionBadItem) {
		t.Errorf("an uncommon brooch is already magic: %+v", sh.Warnings)
	}
}

func TestInfusionWarningsDuplicate(t *testing.T) {
	lib := infusionLib(t, nil)
	two := mustCompute(t, infChar(2, worn("shield", "infusion:enhanced_defense"), worn("shield", "infusion:enhanced_defense")), lib, Ruleset{})
	if !hasWarning(two, WarnInfusionDuplicate) {
		t.Errorf("one infusion on two shields: %+v", two.Warnings)
	}
	both := mustCompute(t, infChar(2, worn("longsword", "infusion:enhanced_weapon", "infusion:enhanced_defense")), lib, Ruleset{})
	if !hasWarning(both, WarnInfusionDuplicate) {
		t.Errorf("two infusions on one sword: %+v", both.Warnings)
	}
}

func TestInfusionLimit(t *testing.T) {
	lib := infusionLib(t, nil)
	armour := worn("scale_mail", "infusion:resistant_armor:fire")
	armour.Attuned = true
	three := []InventoryItem{armour, worn("shield", "infusion:enhanced_defense"), worn("longsword", "infusion:enhanced_weapon")}
	if sh := mustCompute(t, infChar(5, three...), lib, Ruleset{}); !hasWarning(sh, WarnInfusionOverLimit) {
		t.Errorf("3 infused items at level 5 (limit 2): %+v", sh.Warnings)
	}
	if sh := mustCompute(t, infChar(6, three...), lib, Ruleset{}); hasWarning(sh, WarnInfusionOverLimit) {
		t.Errorf("3 infused items at level 6 (limit 3): %+v", sh.Warnings)
	}
	// Two tags on one entry count as two.
	doubled := []InventoryItem{worn("shield", "infusion:enhanced_defense"), worn("longsword", "infusion:enhanced_weapon", "infusion:enhanced_defense")}
	if sh := mustCompute(t, infChar(2, doubled...), lib, Ruleset{}); !hasWarning(sh, WarnInfusionOverLimit) {
		t.Errorf("3 infusion tags at level 2 (limit 2): %+v", sh.Warnings)
	}
}

func TestInfusionWarningsBadOption(t *testing.T) {
	lib := infusionLib(t, nil)
	for _, tag := range []string{"infusion:resistant_armor", "infusion:resistant_armor:psychic", "infusion:enhanced_defense:fire"} {
		item := worn("scale_mail", tag)
		item.Attuned = true
		if sh := mustCompute(t, infChar(6, item), lib, Ruleset{}); !hasWarning(sh, WarnInfusionBadOption) {
			t.Errorf("%s: want infusion_bad_option: %+v", tag, sh.Warnings)
		}
	}
}

func TestInfusionWarningsQuiet(t *testing.T) {
	lib := infusionLib(t, nil)
	sh := mustCompute(t, infChar(2, worn("shield", "infusion:enhanced_defense")), lib, Ruleset{})
	for _, code := range infusionCodes {
		if hasWarning(sh, code) {
			t.Errorf("unexpected %s: %+v", code, sh.Warnings)
		}
	}
}

var replicateFiles = map[string]string{
	"features/replicate.json": `[
		{"id":"inf_rep","name":"Infusion: Replicate Magic Item","origin":"class","tags":["artificer_infusion"],"repeatable":true,
			"infusion":{"id":"replicate_magic_item","items":[{}],"item_choice":"item"},
			"choices":[{"id":"item","prompt":"Choose a magic item","kind":"pick","count":1,"filter":{"type":"item","tag":"replicable_art","class_id":"art"}}]},
		{"id":"pick_a","name":"Pick A","origin":"class","choices":[{"id":"infusions","prompt":"Choose","kind":"pick","count":1,"filter":{"type":"feature_tag","tag":"artificer_infusion"}}]},
		{"id":"pick_b","name":"Pick B","origin":"class","choices":[{"id":"infusions","prompt":"Choose","kind":"pick","count":1,"filter":{"type":"feature_tag","tag":"artificer_infusion"}}]}]`,
	"items/replicable.json": `[
		{"id":"cloak","name":"Cloak","kind":"other","rarity":"uncommon","tags":["replicable_art_10"]},
		{"id":"bag","name":"Bag","kind":"other","rarity":"uncommon","tags":["replicable_art_2"]}]`,
}

// repChar is an art character whose two hosts both picked Replicate, with the given item picks.
func repChar(level int, itemA, itemB string, inv ...InventoryItem) Character {
	c := infChar(level, inv...)
	c.FeatureIDs = []string{"pick_a", "pick_b"}
	c.Selections = []Selection{
		{FeatureID: "pick_a", ChoiceID: "infusions", Picked: []string{"inf_rep"}},
		{FeatureID: "pick_b", ChoiceID: "infusions", Picked: []string{"inf_rep"}},
	}
	if itemA != "" {
		c.Selections = append(c.Selections, Selection{FeatureID: "inf_rep@pick_a:infusions", ChoiceID: "item", Picked: []string{itemA}})
	}
	if itemB != "" {
		c.Selections = append(c.Selections, Selection{FeatureID: "inf_rep@pick_b:infusions", ChoiceID: "item", Picked: []string{itemB}})
	}
	return c
}

func optionFor(t *testing.T, opts []EligibleOption, id string) EligibleOption {
	t.Helper()
	i := slices.IndexFunc(opts, func(o EligibleOption) bool { return o.OptionID == id })
	if i < 0 {
		t.Fatalf("%s not offered: %+v", id, opts)
	}
	return opts[i]
}

func TestItemPoolOptions(t *testing.T) {
	lib := infusionLib(t, replicateFiles)
	opts, err := ChoiceOptions(repChar(9, "", ""), lib, Ruleset{}, "inf_rep@pick_a:infusions", "item")
	if err != nil {
		t.Fatal(err)
	}
	if o := optionFor(t, opts, "bag"); !o.Eligible {
		t.Errorf("bag at level 9: %+v", o)
	}
	if o := optionFor(t, opts, "cloak"); o.Eligible || !strings.Contains(o.Reason, "level 10") {
		t.Errorf("cloak at level 9: %+v", o)
	}
	if slices.ContainsFunc(opts, func(o EligibleOption) bool { return o.OptionID == "shield" }) {
		t.Errorf("untagged items aren't in the pool: %+v", opts)
	}
}

func TestReplicateInfusion(t *testing.T) {
	lib := infusionLib(t, replicateFiles)
	rep := func(id string) InventoryItem { return worn(id, "infusion:replicate_magic_item") }
	sh := mustCompute(t, repChar(10, "bag", "cloak", rep("cloak"), rep("bag")), lib, Ruleset{})
	for _, code := range append(infusionCodes, WarnNotInPool) {
		if hasWarning(sh, code) {
			t.Errorf("unexpected %s: %+v", code, sh.Warnings)
		}
	}
	if sh := mustCompute(t, repChar(10, "bag", "cloak", rep("cloak"), rep("bag"), rep("bag")), lib, Ruleset{}); !hasWarning(sh, WarnInfusionDuplicate) {
		t.Errorf("the bag replicated twice: %+v", sh.Warnings)
	}
	if sh := mustCompute(t, repChar(10, "bag", "cloak", rep("longsword")), lib, Ruleset{}); !hasWarning(sh, WarnInfusionBadItem) {
		t.Errorf("a longsword wasn't chosen: %+v", sh.Warnings)
	}
}

func TestItemPoolAlreadyChosen(t *testing.T) {
	lib := infusionLib(t, replicateFiles)
	opts, err := ChoiceOptions(repChar(10, "bag", ""), lib, Ruleset{}, "inf_rep@pick_b:infusions", "item")
	if err != nil {
		t.Fatal(err)
	}
	if o := optionFor(t, opts, "bag"); o.Eligible || o.Reason != "already chosen" {
		t.Errorf("bag chosen by the other instance: %+v", o)
	}
}

func TestItemPoolNotInPool(t *testing.T) {
	lib := infusionLib(t, replicateFiles)
	if sh := mustCompute(t, repChar(10, "longsword", ""), lib, Ruleset{}); !hasWarning(sh, WarnNotInPool) {
		t.Errorf("a longsword isn't replicable: %+v", sh.Warnings)
	}
}

// An infusion that needs attunement gates only its own effects: an unattuned infused shield keeps its
// own +2 AC and any +X tag.
func TestInfusionAttunementKeepsBaseItem(t *testing.T) {
	extra := map[string]string{"features/more.json": `[{"id":"inf_rep_shield","name":"Infusion: Repulsion Shield","origin":"class",
		"infusion":{"id":"repulsion_shield","items":[{"kind":"shield"}],"requires_attunement":true,"bonus":1}}]`}
	lib := infusionLib(t, extra)
	c := infChar(6, worn("shield", "infusion:repulsion_shield"))
	c.FeatureIDs = []string{"inf_rep_shield"}
	if sh := mustCompute(t, c, lib, Ruleset{}); sh.AC != 12 {
		t.Errorf("unattuned Repulsion Shield: AC %d, want 12 (the shield's own +2)", sh.AC)
	}
	c.Inventory[0].Attuned = true
	if sh := mustCompute(t, c, lib, Ruleset{}); sh.AC != 13 {
		t.Errorf("attuned Repulsion Shield: AC %d, want 13", sh.AC)
	}
	c.Inventory[0] = worn("longsword", "+1", "infusion:repulsion_shield")
	plainSword := infChar(6, worn("longsword", "+1"))
	if got, want := taggedAttack(t, mustCompute(t, c, lib, Ruleset{}), "Longsword +1 (Repulsion Shield)").ToHit,
		taggedAttack(t, mustCompute(t, plainSword, lib, Ruleset{}), "Longsword +1").ToHit; got != want {
		t.Errorf("unattuned infused +1 sword to hit %d, want %d (the +1 stays)", got, want)
	}
}

// A stack of infused items is several infused items: each counts toward the limit, and the stack warns.
func TestInfusionStack(t *testing.T) {
	lib := infusionLib(t, nil)
	stack := worn("longsword", "infusion:enhanced_weapon")
	stack.Quantity = 5
	sh := mustCompute(t, infChar(10, stack), lib, Ruleset{})
	if !hasWarning(sh, WarnInfusionDuplicate) {
		t.Errorf("5 infused longswords in one stack: %+v", sh.Warnings)
	}
	if !hasWarning(sh, WarnInfusionOverLimit) {
		t.Errorf("5 infused longswords exceed the limit of 4: %+v", sh.Warnings)
	}
}

var armorModFiles = map[string]string{
	"features/armor_mods.json": `[
		{"id":"armor_mods","name":"Armor Modifications","origin":"class","modifiers":[{"target":"armor_modifications","kind":"set","value":1}]},
		{"id":"model","name":"Model","origin":"class","actions":[{"name":"Thunder Gauntlets","type":"action","is_attack":true,"armor_weapon":true,
			"attack":{"ability":"int","damage_dice":"1d8","damage_type":"thunder","range_normal":5}}]},
		{"id":"inf_boots","name":"Infusion: Boots of the Winding Path","origin":"class",
			"infusion":{"id":"boots_of_the_winding_path","items":[{"tag":"boots"}],"requires_attunement":true,
				"actions":[{"name":"Winding Path","type":"bonus_action","description":"Teleport."}]}},
		{"id":"inf_helm","name":"Infusion: Helm of Awareness","origin":"class",
			"infusion":{"id":"helm_of_awareness","items":[{"tag":"helmet"}],"requires_attunement":true,
				"modifiers":[{"target":"initiative","kind":"advantage"}]}}]`,
	"items/parts.json": `[
		{"id":"boots","name":"Boots","kind":"other","tags":["boots"]},
		{"id":"helmet","name":"Helmet","kind":"other","tags":["helmet"]}]`,
}

// armourer is an art character with the model weapon, both part infusions and (optionally) Armor Modifications.
func armourer(level int, mods bool, inv ...InventoryItem) Character {
	c := infChar(level, inv...)
	c.FeatureIDs = []string{"model", "inf_boots", "inf_helm"}
	if mods {
		c.FeatureIDs = append(c.FeatureIDs, "armor_mods")
	}
	return c
}

func attuned(it InventoryItem) InventoryItem {
	it.Attuned = true
	return it
}

func TestArmorModsWeaponSlot(t *testing.T) {
	lib := infusionLib(t, armorModFiles)
	plain := mustCompute(t, armourer(10, true, worn("scale_mail")), lib, Ruleset{})
	sh := mustCompute(t, armourer(10, true, worn("scale_mail", "infusion:enhanced_weapon")), lib, Ruleset{})
	if sh.AC != plain.AC {
		t.Errorf("AC %d, want %d: a weapon infusion on the armour isn't armour", sh.AC, plain.AC)
	}
	got, base := taggedAttack(t, sh, "Thunder Gauntlets"), taggedAttack(t, plain, "Thunder Gauntlets")
	if got.ToHit != base.ToHit+2 || got.DamageBonus != base.DamageBonus+2 {
		t.Errorf("gauntlets %+v, want +2 over %+v", got, base)
	}
	if hasWarning(sh, WarnInfusionBadItem) {
		t.Errorf("unexpected bad item: %+v", sh.Warnings)
	}
}

func TestArmorModsFourSlots(t *testing.T) {
	lib := infusionLib(t, armorModFiles)
	four := []string{"infusion:enhanced_defense", "infusion:boots_of_the_winding_path", "infusion:helm_of_awareness", "infusion:enhanced_weapon"}
	plain := mustCompute(t, armourer(10, true, worn("scale_mail")), lib, Ruleset{})
	sh := mustCompute(t, armourer(10, true, attuned(worn("scale_mail", four...))), lib, Ruleset{})
	for _, code := range infusionCodes {
		if hasWarning(sh, code) {
			t.Errorf("unexpected %s: %+v", code, sh.Warnings)
		}
	}
	if sh.AC != plain.AC+2 || !hasInitiativeAdvantage(sh) {
		t.Errorf("AC %d (want %d), initiative advantage %v", sh.AC, plain.AC+2, hasInitiativeAdvantage(sh))
	}
	if sh := mustCompute(t, armourer(10, true, attuned(worn("scale_mail", append(four[1:], "infusion:resistant_armor:fire", "infusion:enhanced_defense")...))), lib, Ruleset{}); !hasWarning(sh, WarnInfusionDuplicate) {
		t.Errorf("two chest infusions: %+v", sh.Warnings)
	}
	if sh := mustCompute(t, armourer(10, true, attuned(worn("scale_mail", append(four, "infusion:enhanced_arcane_focus")...))), lib, Ruleset{}); !hasWarning(sh, WarnInfusionDuplicate) {
		t.Errorf("five infusions on the armour: %+v", sh.Warnings)
	}
}

// At art 9 the limit is 3: three other items plus two on the armour are fine, four others aren't.
func TestArmorModsLimit(t *testing.T) {
	lib := infusionLib(t, armorModFiles)
	others := []InventoryItem{worn("shield", "infusion:enhanced_defense"), worn("longsword", "infusion:enhanced_weapon"), attuned(worn("wand", "infusion:enhanced_arcane_focus"))}
	armour := attuned(worn("scale_mail", "infusion:boots_of_the_winding_path", "infusion:helm_of_awareness"))
	if sh := mustCompute(t, armourer(9, true, append(slices.Clone(others), armour)...), lib, Ruleset{}); hasWarning(sh, WarnInfusionOverLimit) {
		t.Errorf("3 + 2 on the armour at limit 3: %+v", sh.Warnings)
	}
	more := append(slices.Clone(others), worn("longsword", "infusion:enhanced_weapon"), attuned(worn("scale_mail", "infusion:helm_of_awareness")))
	if sh := mustCompute(t, armourer(9, true, more...), lib, Ruleset{}); !hasWarning(sh, WarnInfusionOverLimit) {
		t.Errorf("4 others at limit 3: %+v", sh.Warnings)
	}
}

func TestArmorModsAttunement(t *testing.T) {
	lib := infusionLib(t, armorModFiles)
	sh := mustCompute(t, armourer(10, true, attuned(worn("scale_mail", "infusion:boots_of_the_winding_path", "infusion:helm_of_awareness"))), lib, Ruleset{})
	if sh.Attunement.Attuned != 2 {
		t.Errorf("attuned = %d, want 2: each infusion on the armour needs its own attunement", sh.Attunement.Attuned)
	}
}

func TestArmorModsOff(t *testing.T) {
	lib := infusionLib(t, armorModFiles)
	for _, tags := range [][]string{{"infusion:boots_of_the_winding_path"}, {"infusion:enhanced_weapon"}} {
		if sh := mustCompute(t, armourer(10, false, attuned(worn("scale_mail", tags...))), lib, Ruleset{}); !hasWarning(sh, WarnInfusionBadItem) {
			t.Errorf("%v on armour without Armor Modifications: %+v", tags, sh.Warnings)
		}
	}
	two := attuned(worn("scale_mail", "infusion:enhanced_defense", "infusion:resistant_armor:fire"))
	if sh := mustCompute(t, armourer(10, false, two), lib, Ruleset{}); !hasWarning(sh, WarnInfusionDuplicate) {
		t.Errorf("two infusions without Armor Modifications: %+v", sh.Warnings)
	}
}

func hasInitiativeAdvantage(sh Sheet) bool {
	return slices.ContainsFunc(sh.Notes, func(m Modifier) bool { return m.Target == TargetInitiative && m.Kind == ModAdvantage })
}

// A weapon infusion that can't go on the armour warns, and adds no AC: AC comes only from infusions
// that fit armour.
func TestWeaponInfusionOnArmourAddsNoAC(t *testing.T) {
	lib := infusionLib(t, armorModFiles)
	plain := mustCompute(t, armourer(5, false, worn("scale_mail")), lib, Ruleset{})
	sh := mustCompute(t, armourer(5, false, worn("scale_mail", "infusion:enhanced_weapon")), lib, Ruleset{})
	if !hasWarning(sh, WarnInfusionBadItem) || sh.AC != plain.AC {
		t.Errorf("AC %d (want %d), bad item warned %v", sh.AC, plain.AC, hasWarning(sh, WarnInfusionBadItem))
	}
}
