package character

// infusions.go - artificer infusions. An infusion is a feature with an Infusion block; the character
// knows it by having the feature. An inventory entry tagged infusion:<id> (infusion:<id>:<option> for
// one that takes an option) becomes the infused magic item: resolveInvItem applies the infusion after
// the +X and word tags, so the rest of the engine sees an ordinary magic item, equipped and attuned
// like any other.

import (
	"slices"
	"strings"
)

// TargetInfusionsMax is how many infusions the character can have active at once ("Infused Items").
// Every infusion tag counts, so armour carrying several infusions counts each one.
const TargetInfusionsMax = "infusions.max"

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
	known map[string]knownInfusion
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
			case it.Weapon != nil:
				ws := *it.Weapon
				ws.MagicBonus += bonus
				it.Weapon = &ws
			case it.Kind == ItemArmour || it.Kind == ItemShield:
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
