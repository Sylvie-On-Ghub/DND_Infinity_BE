package character

// infusions.go - artificer infusions. An infusion is a feature with an Infusion block; the character
// knows it by having the feature. An inventory entry tagged infusion:<id> (infusion:<id>:<option> for
// one that takes an option) becomes the infused magic item: resolveInvItem applies the infusion after
// the +X and word tags, so the rest of the engine sees an ordinary magic item, equipped and attuned
// like any other.

import (
	"fmt"
	"slices"
	"strconv"
	"strings"
)

// TargetInfusionsMax is how many infusions the character can have active at once ("Infused Items").
// Every infusion tag counts, so armour carrying several infusions counts each one.
const TargetInfusionsMax = "infusions.max"

// Armor Modifications (Armorer, level 9): with this ModSet flag the worn armour holds one infusion per
// part (chest, boots, helmet, weapon). A weapon-part infusion's bonus goes to armor_weapon.magic,
// which the model's weapon attacks add to hit and damage.
const (
	TargetArmorModifications = "armor_modifications"
	TargetArmorWeaponMagic   = "armor_weapon.magic"
)

// armorSlots are the parts of Armorer armour, in the order a tag is fitted to them.
var armorSlots = []struct {
	name string
	as   func(armour Item) Item
}{
	{"chest", func(a Item) Item { return a }},
	{"boots", func(Item) Item { return Item{ID: "boots", Kind: ItemOther, Tags: []string{"boots"}} }},
	{"helmet", func(Item) Item { return Item{ID: "helmet", Kind: ItemOther, Tags: []string{"helmet"}} }},
	{"weapon", func(Item) Item { return Item{ID: "armor_weapon", Kind: ItemWeapon, Weapon: &WeaponStats{Category: "simple"}} }},
}

// armorSlot is the first part of the armour the infusion fits, or "".
func armorSlot(d Infusion, armour Item) string {
	for _, s := range armorSlots {
		if d.matches(s.as(armour)) {
			return s.name
		}
	}
	return ""
}

// Infusion warnings. Like everything else they never reject: the tag stays, and a known infusion still
// applies to an item it shouldn't be on.
const (
	WarnInfusionUnknown   WarningCode = "infusion_unknown"    // the character doesn't know it, or no such infusion
	WarnInfusionBadItem   WarningCode = "infusion_bad_item"   // the item doesn't qualify, or is already magic
	WarnInfusionDuplicate WarningCode = "infusion_duplicate"  // one infusion on two items, or two on one item
	WarnInfusionOverLimit WarningCode = "infusion_over_limit" // more infusions than Infused Items allows
	WarnInfusionBadOption WarningCode = "infusion_bad_option" // a missing, unknown or unwanted option
)

type Infusion struct {
	ID                 string           `json:"id"`
	Items              []InfusionTarget `json:"items"` // the item qualifies if it matches any entry
	RequiresAttunement bool             `json:"requires_attunement,omitempty"`
	Bonus              int              `json:"bonus,omitempty"`        // +X on a weapon (hit and damage) or armour/shield (AC)
	BonusTiers         []InfusionBonus  `json:"bonus_tiers,omitempty"`  // by the level the infusion scales with
	BonusTarget        string           `json:"bonus_target,omitempty"` // for other items: the bonus is an add modifier on this target (spell.attack)
	Modifiers          []Modifier       `json:"modifiers,omitempty"`    // "{option}" in a Target is replaced by the tag's option
	Actions            []Action         `json:"actions,omitempty"`
	Options            []string         `json:"options,omitempty"`     // allowed option values; empty = takes no option
	ItemChoice         string           `json:"item_choice,omitempty"` // Replicate: the host must be an item picked in this choice of the feature
	Rules              string           `json:"rules,omitempty"`       // appended to the item's description
}

// InfusionTarget is one kind of item an infusion can go on. Every field that is set must match; a
// target with none set matches any item.
type InfusionTarget struct {
	Kind           ItemKind `json:"kind,omitempty"`
	Tag            string   `json:"tag,omitempty"`
	ID             string   `json:"id,omitempty"`
	WeaponProperty string   `json:"weapon_property,omitempty"`
}

type InfusionBonus struct {
	MinLevel int `json:"min_level"`
	Bonus    int `json:"bonus"`
}

// infusionCtx is what the character knows: the infusions it can apply, by Infusion.ID.
type infusionCtx struct {
	known     map[string]knownInfusion
	armorMods bool // Armor Modifications: armour holds one infusion per part
}

// partsArmour says whether the item is armour whose parts are infused separately.
func (inf infusionCtx) partsArmour(it Item) bool {
	return inf.armorMods && it.Kind == ItemArmour
}

type knownInfusion struct {
	def       Infusion
	name      string // the feature's name, without a leading "Infusion: "
	featureID string // instance id, for Replicate's item choice
	level     int    // the scale level of the feature that granted it
}

func (inf *infusionCtx) learn(f Feature, level int) {
	if f.Infusion == nil {
		return
	}
	if inf.known == nil {
		inf.known = map[string]knownInfusion{}
	}
	if _, ok := inf.known[f.Infusion.ID]; ok {
		return // a repeatable infusion picked twice: the first instance stands for it
	}
	inf.known[f.Infusion.ID] = knownInfusion{
		def: *f.Infusion, name: strings.TrimPrefix(f.Name, "Infusion: "), featureID: f.ID, level: level,
	}
}

// matches says whether the item is one the infusion can go on.
func (d Infusion) matches(it Item) bool {
	return slices.ContainsFunc(d.Items, func(t InfusionTarget) bool {
		if t.Kind != "" && t.Kind != it.Kind {
			return false
		}
		if t.Tag != "" && !contains(it.Tags, t.Tag) {
			return false
		}
		if t.ID != "" && t.ID != it.ID {
			return false
		}
		if t.WeaponProperty != "" && (it.Weapon == nil || !contains(it.Weapon.Attack.Properties, t.WeaponProperty)) {
			return false
		}
		return true
	})
}

func (d Infusion) bonusAt(level int) int {
	bonus, best := d.Bonus, 0
	for _, t := range d.BonusTiers {
		if t.MinLevel <= level && t.MinLevel > best {
			bonus, best = t.Bonus, t.MinLevel
		}
	}
	return bonus
}

// applyInfusions returns the item as the entry's known infusions make it. Unknown ones are skipped;
// infusionWarnings explains them. The library's copy is left alone.
func applyInfusions(it Item, tags []infusionTag, inf infusionCtx) Item {
	cloned := false
	for _, tag := range tags {
		k, ok := inf.known[tag.ID]
		if !ok {
			continue
		}
		if !cloned {
			it.Modifiers, it.Actions, cloned = slices.Clone(it.Modifiers), slices.Clone(it.Actions), true
		}
		d := k.def
		src := "infusion:" + d.ID
		if bonus := d.bonusAt(k.level); bonus != 0 {
			switch {
			case inf.partsArmour(it) && armorSlot(d, it) == "weapon":
				it.Modifiers = append(it.Modifiers, Modifier{Target: TargetArmorWeaponMagic, Kind: ModAdd, Value: bonus, SourceID: src})
			case it.Weapon != nil:
				ws := *it.Weapon
				ws.MagicBonus += bonus
				it.Weapon = &ws
			case (it.Kind == ItemArmour || it.Kind == ItemShield) && d.matches(it): // a misplaced weapon infusion adds no AC
				it.Modifiers = append(it.Modifiers, Modifier{Target: TargetAC, Kind: ModAdd, Value: bonus, SourceID: src + ":" + it.ID})
			case d.BonusTarget != "":
				it.Modifiers = append(it.Modifiers, Modifier{Target: d.BonusTarget, Kind: ModAdd, Value: bonus, SourceID: src})
			}
		}
		for _, m := range d.Modifiers {
			m.Target = strings.ReplaceAll(m.Target, "{option}", tag.Option)
			it.Modifiers = append(it.Modifiers, withSource(m, src))
		}
		it.Actions = append(it.Actions, d.Actions...)
		if d.Rules != "" {
			it.Description = strings.TrimSpace(it.Description + " " + d.Rules)
		}
		it.RequiresAttunement = it.RequiresAttunement || d.RequiresAttunement
		if it.Name == "" {
			it.Name = it.ID
		}
		it.Name += " (" + k.name + ")"
	}
	return it
}

// infusionWarnings checks every infusion tag in the inventory, equipped or not. limit is infusions.max.
func infusionWarnings(c Character, lib Library, inf infusionCtx, limit int, selections []Selection) []Warning {
	var out []Warning
	warn := func(code WarningCode, ref, msg string) {
		out = append(out, mkWarning(code, "", "", "", ref, msg))
	}
	finder, _ := lib.(interface{ Infusion(id string) (Feature, bool) })

	total, onArmour, armourSeen := 0, 0, false
	entriesOf := map[string][]string{} // infusion id -> item ids of the entries carrying it
	for i, e := range c.Inventory {
		_, bonus, tags, _ := parseItemTags(e.Tags)
		if len(tags) == 0 {
			continue
		}
		total += len(tags) * max(e.Quantity, 1) // each item in a stack is infused separately
		it, err := resolveInvItem(lib, InventoryItem{ItemID: e.ItemID, Custom: e.Custom, ID: e.ID}, i, infusionCtx{})
		if err != nil {
			continue // already warned as an unknown item
		}
		ref := e.ID
		if ref == "" {
			ref = fmt.Sprintf("%d", i+1)
		}
		if e.Quantity > 1 {
			warn(WarnInfusionDuplicate, ref+":stack", fmt.Sprintf("%d × %s share an infusion tag; each infused item is its own entry", e.Quantity, it.Name))
		}
		parts := inf.partsArmour(it)
		switch {
		case parts && len(tags) > len(armorSlots):
			warn(WarnInfusionDuplicate, ref+":several", fmt.Sprintf("%s carries %d infusions; armour holds at most %d, one per part", it.Name, len(tags), len(armorSlots)))
		case !parts && len(tags) > 1:
			warn(WarnInfusionDuplicate, ref+":several", fmt.Sprintf("%s carries %d infusions; an item holds only one", it.Name, len(tags)))
		}
		if parts && e.Equipped && !armourSeen {
			armourSeen, onArmour = true, len(tags) // the worn armour's parts get the +2 allowance
		}
		slotUsed := map[string]bool{}
		for _, tag := range tags {
			tref := ref + ":" + tag.String()
			k, ok := inf.known[tag.ID]
			if !ok {
				if f, exists := lookupInfusion(finder, tag.ID); exists {
					warn(WarnInfusionUnknown, tref, fmt.Sprintf("%s is infused with %s, which you don't know", it.Name, f.Name))
				} else {
					warn(WarnInfusionUnknown, tref, fmt.Sprintf("%s: there is no infusion %q", it.Name, tag.ID))
				}
				continue
			}
			d := k.def
			entriesOf[d.ID] = append(entriesOf[d.ID], it.ID)
			switch {
			case d.ItemChoice != "":
				if !contains(pickedItems(selections, k.featureID, d.ItemChoice), it.ID) {
					warn(WarnInfusionBadItem, tref, fmt.Sprintf("%s isn't one of the items you chose for %s", it.Name, k.name))
				}
			case parts:
				switch slot := armorSlot(d, it); {
				case slot == "":
					warn(WarnInfusionBadItem, tref, fmt.Sprintf("%s fits no part of %s (chest, boots, helmet or weapon)", k.name, it.Name))
				case slotUsed[slot]:
					warn(WarnInfusionDuplicate, tref, fmt.Sprintf("%s already has an infusion on its %s", it.Name, slot))
				default:
					slotUsed[slot] = true
				}
				if it.Rarity != "" || bonus != 0 {
					warn(WarnInfusionBadItem, tref, fmt.Sprintf("%s is already magic; infusions go on nonmagical items", it.Name))
				}
			case !d.matches(it):
				warn(WarnInfusionBadItem, tref, fmt.Sprintf("%s can't go on %s", k.name, it.Name))
			case it.Rarity != "" || bonus != 0:
				warn(WarnInfusionBadItem, tref, fmt.Sprintf("%s is already magic; infusions go on nonmagical items", it.Name))
			}
			switch {
			case len(d.Options) > 0 && tag.Option == "":
				warn(WarnInfusionBadOption, tref, fmt.Sprintf("%s needs one of: %s (infusion:%s:<option>)", k.name, strings.Join(d.Options, ", "), d.ID))
			case len(d.Options) > 0 && !contains(d.Options, tag.Option):
				warn(WarnInfusionBadOption, tref, fmt.Sprintf("%s: %q isn't one of %s", k.name, tag.Option, strings.Join(d.Options, ", ")))
			case len(d.Options) == 0 && tag.Option != "":
				warn(WarnInfusionBadOption, tref, fmt.Sprintf("%s takes no option, but %q was given", k.name, tag.Option))
			}
		}
	}

	for _, id := range sortedKeys(entriesOf) {
		items, d := entriesOf[id], inf.known[id].def
		if d.ItemChoice == "" {
			if len(items) > 1 {
				warn(WarnInfusionDuplicate, id, fmt.Sprintf("%s is on %d items; each infusion goes on one", inf.known[id].name, len(items)))
			}
			continue
		}
		seen := map[string]bool{}
		for _, item := range items {
			if seen[item] {
				warn(WarnInfusionDuplicate, id+":"+item, fmt.Sprintf("%s is replicated more than once", item))
			}
			seen[item] = true
		}
	}

	// With Armor Modifications the limit rises by 2, but the extra two must be on the worn armour.
	switch off := total - onArmour; {
	case inf.armorMods && (off > limit || total > limit+2):
		warn(WarnInfusionOverLimit, fmt.Sprintf("%d/%d+2", total, limit),
			fmt.Sprintf("%d infusions are active (%d on your armour) but you can keep %d, plus 2 more on your armour", total, onArmour, limit))
	case !inf.armorMods && total > limit:
		warn(WarnInfusionOverLimit, fmt.Sprintf("%d/%d", total, limit),
			fmt.Sprintf("%d infusions are active but you can keep %d at once", total, limit))
	}
	return out
}

func lookupInfusion(finder interface{ Infusion(id string) (Feature, bool) }, id string) (Feature, bool) {
	if finder == nil {
		return Feature{}, false
	}
	return finder.Infusion(id)
}

// pickedItems is every item picked in choice choiceID of any instance of the feature (a repeatable
// infusion picked twice has two instances, each with its own pick).
func pickedItems(selections []Selection, featureID, choiceID string) []string {
	base := baseFeatureID(featureID)
	var out []string
	for _, sel := range selections {
		if sel.ChoiceID == choiceID && baseFeatureID(sel.FeatureID) == base {
			out = append(out, sel.Picked...)
		}
	}
	return out
}

// itemPoolLevel reads an item pool tag: an item tagged <tag>_<N> is in the pool from level N.
func itemPoolLevel(it Item, tag string) (level int, ok bool) {
	for _, t := range it.Tags {
		rest, found := strings.CutPrefix(t, tag+"_")
		if !found {
			continue
		}
		if n, err := strconv.Atoi(rest); err == nil && n > 0 {
			return n, true
		}
	}
	return 0, false
}

// withoutAttunement is the context minus the infusions that need attunement: what an unattuned item gets.
func (inf infusionCtx) withoutAttunement() infusionCtx {
	out := infusionCtx{known: map[string]knownInfusion{}, armorMods: inf.armorMods}
	for id, k := range inf.known {
		if !k.def.RequiresAttunement {
			out.known[id] = k
		}
	}
	return out
}

// attunementsFor is how many attunements an attuned entry uses: one, except Armorer armour, where each
// part infusion that needs attunement needs its own.
func attunementsFor(it Item, tags []string, inf infusionCtx) int {
	if !inf.partsArmour(it) {
		return 1
	}
	_, _, infusions, _ := parseItemTags(tags)
	n := 0
	for _, t := range infusions {
		if k, ok := inf.known[t.ID]; ok && k.def.RequiresAttunement {
			n++
		}
	}
	return max(n, 1)
}
