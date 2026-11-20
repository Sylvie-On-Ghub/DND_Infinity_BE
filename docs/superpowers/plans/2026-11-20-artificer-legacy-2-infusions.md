# Artificer (Legacy) Step 2: Infusions Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Artificers learn infusions as class picks, and `infusion:<id>` tags on inventory entries turn plain items into the infused magic items, with level scaling, item checks and the infused-item limit.

**Architecture:** An infusion is a feature with a new `infusion` block. `resolveInvItem` already applies `+X` tags. It now also applies infusion tags, using an `infusionCtx` that holds the infusions the character knows and the level each one scales by. One checker, `infusionWarnings`, produces the five warnings. Replicate Magic Item adds an `item` choice pool. The content goes in `legacy-classes` and `example/items`.

**Tech Stack:** Go (package `character` at the repo root), JSON content, `go test`.

**Spec:** `docs/superpowers/specs/2026-11-19-artificer-legacy-design.md` (section 2, Infusions)

## Global Constraints

- Work on branch `artificer-legacy`, which already has step 1. `content/` is gitignored. Commits carry Go code and tests; the content is verified by tests and `go run ./cmd/contentcheck`.
- Permissive: nothing is rejected. Problems are warnings: `infusion_unknown`, `infusion_bad_item`, `infusion_duplicate`, `infusion_over_limit`, `infusion_bad_option`.
- Anti-goals from the spec:
  - No infusion bonus without the item. Effects apply only through the inventory entry, so only while it's equipped (and attuned, if required).
  - No silent double counting.
  - No change to how existing classes, items or `+X` tags behave.
- Infusion feature ids are `artificer_legacy_infusion_<id>`, tagged `artificer_infusion`. The tag uses the bare `<id>`: `infusion:enhanced_defense`.
- Rules text is short summaries in our own words, never the official text.

## Review Focus

1. **Unequipped item:** an infused shield in the backpack gives no AC (Task 3 `TestInfusionNeedsEquipped`).
2. **Infusion plus `+X`:** an infusion on a `+1` shield warns `infusion_bad_item` (already magic), and both bonuses still apply, from separate sources (Task 4 `TestInfusionOnMagicItem`).
3. **Limit at level boundaries:** at level 5, three infused items warn over the limit; at level 6 they don't. The limit counts infusion tags, not entries, ready for Armor Modifications (Task 4 `TestInfusionLimit`).
4. **Enhanced weapon bonus:** +1 at artificer 9, +2 at artificer 10. Multiclassing doesn't raise it: an artificer 9 / fighter 5 still gets +1 (Task 3 `TestInfusionBonusScales`).
5. **Existing tags still work:** old `+1` and `silvered` tags behave as before, and tags on non-weapon items other than infusions still warn `bad_item_tag` (Task 2 `TestInfusionTagParsing`).

---

### Task 1: `class_level.<id>` prerequisites

**Files:**
- Modify: `compute.go` (the prerequisite `lookup`, about line 1433; fill the new sheet field)
- Modify: `actions.go` (`prereqMet`)
- Modify: `loader.go` (`checkableTarget`)
- Modify: `character.go` (`Sheet`)
- Test: `compute_test.go`

**Interfaces:**
- Produces:
  - The prerequisite target `class_level.<class id>`, the character's level in that class (0 if none).
  - `Sheet.ClassLevels map[string]int`, json `class_levels`.

- [ ] **Step 1: Write the failing test** `TestClassLevelPrerequisite`.
  - Use a `fakeLib` feature `f` with prerequisite `{Description: "Level 6 Rogue", Target: "class_level.rogue", Min: 6}`.
  - Rogue 5 / wizard 3 with `f`: warns `WarnPrereqUnmet`.
  - Rogue 6: no prerequisite warning.
  - `sh.ClassLevels["rogue"] == 6`.
  - `prereqMet(sh, p)` returns `(true, true)` at rogue 6 and `(false, true)` at rogue 5.
- [ ] **Step 2: Run** `go test -run TestClassLevelPrerequisite .`. Expected: FAIL (`ClassLevels` undefined).
- [ ] **Step 3: Implement.**
  - Add the sheet field, filled from `g.classLevels`.
  - Handle the target in `lookup` and `prereqMet`.
  - In `checkableTarget`, accept it when the class id exists.
- [ ] **Step 4: Run** `go test ./...`. Expected: PASS.
- [ ] **Step 5: Commit** "Check class level prerequisites".

### Task 2: Parsing infusion tags

**Files:**
- Modify: `itemtags.go`
- Test: `itemtags_test.go`

**Interfaces:**
- Produces:
  - `type infusionTag struct{ ID, Option string }`
  - `parseItemTags(tags []string) (words []string, bonus int, infusions []infusionTag, problems []string)`. Update its three callers.
  - A tag matching `^infusion:([a-z0-9_]+)(?::([a-z0-9_]+))?$` is an infusion tag. It is allowed on any item kind and kept in stored form after the `+X` tag and the words, in input order.

- [ ] **Step 1: Write the failing test** `TestInfusionTagParsing`.
  - `cleanItemTags` on a `ring` item (`ItemOther`) with `["infusion:spell_refueling_ring"]` keeps the tag, with no error.
  - On the same ring, `["silvered"]` still errors ("only weapons, armour and shields").
  - On a shield, `["+1", "infusion:enhanced_defense"]` stores `["+1", "infusion:enhanced_defense"]`.
  - `parseItemTags(["infusion:resistant_armor:fire"])` gives `infusionTag{"resistant_armor", "fire"}`.
  - `"infusion:"` and `"infusion:Bad Id"` are problems.
  - `applyItemTags` on a ring with only an infusion tag returns the ring unchanged. The infusion effect is Task 3's.
  - `itemTagProblem` on the ring with only an infusion tag returns "".
- [ ] **Step 2: Run** `go test -run TestInfusionTagParsing .`. Expected: FAIL.
- [ ] **Step 3: Implement.** The `takesItemTags` check applies only to words and `+X`. An entry that carries only infusion tags passes on any kind.
- [ ] **Step 4: Run** `go test ./...`. Expected: PASS. The existing `itemtags_test.go` cases are unchanged.
- [ ] **Step 5: Commit** "Parse infusion tags on inventory items".

### Task 3: The `infusion` block and applying it

**Files:**
- Create: `infusions.go`, holding the types, `infusionCtx`, `applyInfusions` and, in Task 4, the checker
- Modify: `character.go` (`Feature.Infusion *Infusion`, json `infusion,omitempty`)
- Modify: `inventory.go` (`resolveInvItem` takes the ctx)
- Modify: `compute.go` and `actions.go` (pass the ctx; build it in `gather`)
- Modify: `loader.go` (validate the block; index by infusion id)
- Test: `infusions_test.go`

**Interfaces:**
- Consumes: `infusionTag` (Task 2).
- Produces:

```go
type Infusion struct {
	ID                 string           `json:"id"`
	Items              []InfusionTarget `json:"items"`                 // the item qualifies if it matches any entry
	RequiresAttunement bool             `json:"requires_attunement,omitempty"`
	Bonus              int              `json:"bonus,omitempty"`       // +X on a weapon (hit and damage) or armour/shield (AC)
	BonusTiers         []InfusionBonus  `json:"bonus_tiers,omitempty"` // by the level the infusion scales with
	BonusTarget        string           `json:"bonus_target,omitempty"` // for other items: the bonus is an add modifier on this target (spell.attack)
	Modifiers          []Modifier       `json:"modifiers,omitempty"`   // "{option}" in a Target is replaced by the tag's option
	Actions            []Action         `json:"actions,omitempty"`
	Options            []string         `json:"options,omitempty"`     // allowed option values; empty = takes no option
	ItemChoice         string           `json:"item_choice,omitempty"` // Replicate: the host must be an item picked in this choice of the feature
	Rules              string           `json:"rules,omitempty"`       // appended to the item's description
}
type InfusionTarget struct {
	Kind           ItemKind `json:"kind,omitempty"`
	Tag            string   `json:"tag,omitempty"`
	ID             string   `json:"id,omitempty"`
	WeaponProperty string   `json:"weapon_property,omitempty"`
} // every field that is set must match
type InfusionBonus struct{ MinLevel, Bonus int } // json min_level, bonus

type infusionCtx struct {
	known map[string]knownInfusion // by Infusion.ID
}
type knownInfusion struct {
	def       Infusion
	featureID string // instance id, for Replicate's item choice
	level     int    // scaleLevel of the feature that granted it
}
func resolveInvItem(lib Library, inv InventoryItem, index int, inf infusionCtx) (Item, error)
func applyInfusions(it Item, tags []infusionTag, inf infusionCtx) Item
```

- **Library lookup:** the loader rejects two features with the same `infusion.id`, and errors on an infusion with no `items`. `ContentLibrary` gets `Infusion(id string) (Feature, bool)`, reached through an optional interface the same way `AllFeatures` is.
- **Building the ctx:** in `gather`, after features are resolved, add every gathered feature with an `Infusion`, recording its scale level. A fighter 5 / artificer 9 scales at 9.

- [ ] **Step 1: Write the failing tests** in `infusions_test.go`, using a `memPack` library. It has a class `art` whose level 1 grants `inf_def`, `inf_wpn`, `inf_focus` and `inf_resist`, plus items `shield`, `longsword` and `wand`.
  - `inf_def`: id `enhanced_defense`, items `[{kind: armour}, {kind: shield}]`, bonus 1, `bonus_tiers` `[{10, 2}]`.
  - `inf_wpn`: id `enhanced_weapon`, items `[{kind: weapon}]`, the same bonus.
  - `inf_focus`: id `enhanced_arcane_focus`, items `[{id: wand}]`, requires attunement, bonus 1, `bonus_target` `spell.attack`, plus a note modifier.
  - `inf_resist`: id `resistant_armor`, items `[{kind: armour}]`, requires attunement, options `["fire", "cold"]`, modifier `{target: "resist.{option}", kind: "set", value: 1}`.

  Tests:
  - `TestInfusionShieldAC`: art 2 with an equipped shield tagged `infusion:enhanced_defense` has AC 13 (10 + 2 + 1). The entry's view name is "Shield (Enhanced Defense)": the infusion feature's name minus any leading "Infusion: ", in brackets.
  - `TestInfusionNeedsEquipped`: the same shield unequipped gives AC 10.
  - `TestInfusionBonusScales`: the longsword's attack to-hit is 1 higher than untagged at art 9 and 2 higher at art 10. Art 9 / fighter 5 is still +1.
  - `TestInfusionAttunement`: the wand with `enhanced_arcane_focus`, equipped but not attuned, warns `not_attuned` and leaves spell attack unchanged. Attuned, spell attack is +1. Give the class a spellcasting block.
  - `TestInfusionOption`: armour tagged `infusion:resistant_armor:fire`, attuned, gives `Resistances` containing `fire`.
  - `TestInfusionUnknown`: a character without `inf_def` and with the tagged shield gets AC 12 and no infusion effect. The warning is Task 4's; here, only assert the AC.
  - `TestInfusionLoaderChecks`: a duplicate infusion id across two features is an error, and an infusion with no `items` is an error.
- [ ] **Step 2: Run** `go test -run 'TestInfusion' .`. Expected: FAIL (the `Infusion` type is undefined).
- [ ] **Step 3: Implement.**
  - `applyInfusions` runs after `applyItemTags`.
  - For each tag whose id is in `inf.known`:
    - The bonus is the highest tier at or below `level`, else `Bonus`.
    - **Weapon:** add the bonus to `Weapon.MagicBonus`.
    - **Armour or shield:** add an AC modifier with source `infusion:<id>:<item id>`.
    - **Other items** with `BonusTarget`: add an `add` modifier on that target.
    - Append the modifiers (with `{option}` substituted and source `infusion:<id>`), the actions and the rules text.
    - Set `RequiresAttunement` if the infusion requires it. Rename the item.
  - Unknown ids are skipped.
- [ ] **Step 4: Run** `go test ./...`. Expected: PASS.
- [ ] **Step 5: Commit** "Apply artificer infusions to inventory items".

### Task 4: Infusion warnings

**Files:**
- Modify: `infusions.go` (`infusionWarnings`)
- Modify: `compute.go` (call it; the new target `infusions.max`)
- Test: `infusions_test.go`

**Interfaces:**
- Consumes: `infusionCtx`, `Infusion` and `parseItemTags` (Tasks 2–3).
- Produces:
  - The warning codes `WarnInfusionUnknown = "infusion_unknown"`, `WarnInfusionBadItem = "infusion_bad_item"`, `WarnInfusionDuplicate = "infusion_duplicate"`, `WarnInfusionOverLimit = "infusion_over_limit"` and `WarnInfusionBadOption = "infusion_bad_option"`.
  - The modifier target `TargetInfusionsMax = "infusions.max"` (register it as valid). Its value, via `k.apply(TargetInfusionsMax, 0)`, is the limit.
  - `func infusionWarnings(c Character, lib Library, inf infusionCtx, limit int, selections []Selection) []Warning`

**The rules for each warning** (they cover every inventory entry, equipped or not):
- **unknown:** the tag's id isn't in `inf.known`. If the library has the infusion, say "you don't know …"; otherwise "no infusion …".
- **bad_item:** the item matches none of `Items`. Also when the host is already magic: the library item has a non-empty `Rarity`, or the entry has a `+X` tag. Exception: an infusion with `ItemChoice` (Replicate). Its host must be an item id picked in that choice of `featureID`, or of any instance of the same base feature. Otherwise it's bad_item.
- **duplicate:**
  - one entry with two infusion tags
  - one infusion id on two entries, except an `ItemChoice` infusion on two different item ids
  - an `ItemChoice` infusion on two entries with the same item id
- **over_limit:** the total number of infusion tags across the inventory is greater than `limit`.
- **bad_option:** `Options` is non-empty and the tag has no option or one not in `Options`, or `Options` is empty and the tag has one.

- [ ] **Step 1: Write the failing tests**, reusing Task 3's pack. Add an `art` feature `inf_max` with `infusions.max` set 2 and tiers 6 → 3 and 10 → 4, and add `inf_max` at `art` level 2.
  - `TestInfusionWarningsUnknown`: no `inf_def`, tagged shield: `infusion_unknown`.
  - `TestInfusionWarningsBadItem`: `enhanced_defense` on the longsword: `infusion_bad_item`.
  - `TestInfusionOnMagicItem`:
    - a shield tagged `+1` and `infusion:enhanced_defense` warns `infusion_bad_item`, and AC is 14
    - a library item with rarity `uncommon` warns too
  - `TestInfusionWarningsDuplicate`:
    - two shields with `enhanced_defense`
    - one longsword with two infusion tags (add `inf_wpn`'s tag plus `enhanced_defense`)
    - both warn `infusion_duplicate`
  - `TestInfusionLimit`: three infused entries at art 5 warn `infusion_over_limit`; at art 6 they don't. Two tags on one entry count as 2.
  - `TestInfusionWarningsBadOption`: `infusion:resistant_armor`, `infusion:resistant_armor:psychic` and `infusion:enhanced_defense:fire` each warn `infusion_bad_option`.
  - `TestInfusionWarningsQuiet`: one correctly infused shield at art 2 has none of the five codes.
- [ ] **Step 2: Run** `go test -run 'TestInfusion' .`. Expected: FAIL (undefined codes).
- [ ] **Step 3: Implement.** Compute calls `infusionWarnings` once, with the final calc's limit.
- [ ] **Step 4: Run** `go test ./...`. Expected: PASS.
- [ ] **Step 5: Commit** "Warn about misused infusions".

### Task 5: Item choice pools (Replicate Magic Item)

**Files:**
- Modify: `character.go` (`PoolFilter.ClassID string`, json `class_id,omitempty`; doc comment for `type: "item"`)
- Modify: `compute.go` (`applyFilterPick`; not-in-pool check)
- Modify: `actions.go` (`ChoiceOptions`)
- Modify: `loader.go` (`filterTypes`; `item` needs a `tag` and a known `class_id`)
- Test: `infusions_test.go`

**Interfaces:**
- Produces:
  - The filter `{type: "item", tag: T, class_id: C}`. An item is in the pool when it has a tag `T_<N>` with N a number. It is eligible when the character's level in `C` is at least N; otherwise the reason is "<Class name> level N+".
  - A pick grants nothing.
  - An item picked by another instance of the same base feature's same choice is offered as ineligible, with the reason "already chosen".

- [ ] **Step 1: Write the failing tests.**
  - Add feature `inf_rep` (id `replicate_magic_item`, repeatable, `item_choice` `item`, items `[{}]`) with choice `item` `{type: item, tag: replicable_art, class_id: art}`.
  - Add items `cloak` (rarity uncommon, tags `replicable_art_10`) and `bag` (tags `replicable_art_2`).
  - Host features `pick_a` and `pick_b`, each with a `feature_tag` choice for `artificer_infusion`. Tag `inf_rep` with it.

  Tests:
  - `TestItemPoolOptions`: at art 9, `ChoiceOptions` for `replicate_magic_item@pick_a:infusions` / `item` offers `bag` as eligible and `cloak` as ineligible, with a reason containing "level 10".
  - `TestReplicateInfusion`:
    - art 10, both hosts pick `inf_rep`, the instances pick `bag` and `cloak`
    - inventory: `cloak` and `bag`, each tagged `infusion:replicate_magic_item`, gives none of the five warnings
    - adding a third entry, `bag` tagged the same, warns `infusion_duplicate`
    - a `longsword` tagged `infusion:replicate_magic_item` warns `infusion_bad_item`
  - `TestItemPoolAlreadyChosen`: with `pick_a`'s instance holding `bag`, `pick_b`'s instance offers `bag` as ineligible ("already chosen").
  - `TestItemPoolNotInPool`: picking `longsword` in the item choice warns `not_in_pool`.
- [ ] **Step 2: Run** `go test -run 'TestItemPool|TestReplicate' .`. Expected: FAIL.
- [ ] **Step 3: Implement.** Listing items needs the full item list: add `AllItems() []Item` to `ContentLibrary` behind an optional interface, as `AllFeatures` is.
- [ ] **Step 4: Run** `go test ./...`. Expected: PASS.
- [ ] **Step 5: Commit** "Let choices pick library items, for Replicate Magic Item".

### Task 6: Content (infusions, items, homunculus) and the artificer tests

**Files:**
- Create: `content/legacy-classes/features/artificer_legacy_infusions.json`
- Create: `content/legacy-classes/creatures/artificer_legacy.json`
- Modify: `content/legacy-classes/features/artificer_legacy.json` (Infuse Item, plus the new `infusions_N` features)
- Modify: `content/legacy-classes/classes/artificer_legacy.json` (levels)
- Modify: `content/example/items/gear.json` (plain items; replicable tags on existing items in `gear.json` and `magic.json`)
- Test: `artificer_infusions_test.go` (new)

**Interfaces:**
- Consumes everything above, plus step 1's helpers `loadArtificerLib` and `artificerAt`.

**Content, exactly:**
- **Infuse Item and the follow-up features:**
  - `artificer_legacy_infuse_item` keeps its text and adds:
    - choice `infusions`: pick 4, `{type: feature_tag, tag: artificer_infusion}`
    - modifier `infusions.max` set 2, with tiers 6 → 3, 10 → 4, 14 → 5, 18 → 6. Tiers replace modifiers, so each tier lists its own set modifier.
  - New features `artificer_legacy_infusions_6`, `_10`, `_14` and `_18`, each with choice `infusions` pick 2 from the same pool, at those class levels. That gives 4/6/8/10/12 known.
- **Plain items** (add only if missing; `kind: other`, no rarity):
  - `boots` (tag `boots`)
  - `helmet` (tag `helmet`)
  - `ring` (tag `ring`)
  - `gem_100gp` ("Gem (100 gp)", tag `gem_100gp`, cost 100 gp)
  - Check that `robe` exists and give it the tag `robes` if it has none.
- **The roster.** One feature per infusion: name "Infusion: <Name>", origin `class`, source `artificer_legacy`. The level prerequisite is `class_level.artificer_legacy` min N, with the description "Artificer level N+".

  | id | min level | items | attune | effect |
  |---|---|---|---|---|
  | arcane_propulsion_armor | 14 | `{kind: armour}` | yes | `speed.walk` add 5; action "Force Gauntlet" (1d8 force, thrown 20/60, returns); rules text |
  | armor_of_magical_strength | — | `{kind: armour}` | yes | rules text (6 charges: add Int to Str checks/saves; reaction to avoid prone) |
  | armor_of_tools | — | `{kind: armour}` | no | rules text (integrate a tool; add Int to its checks) |
  | boots_of_the_winding_path | 6 | `{tag: boots}` | yes | bonus action "Winding Path" (teleport up to 15 ft to a space you occupied this turn) |
  | enhanced_arcane_focus | — | ids `rod`, `staff_arcane_focus`, `wand`, `wooden_staff`, `yew_wand` | yes | bonus 1, tier 10 → 2, `bonus_target` `spell.attack`; note: spell attacks ignore half cover |
  | enhanced_defense | — | `{kind: armour}`, `{kind: shield}` | no | bonus 1, tier 10 → 2 |
  | enhanced_weapon | — | `{kind: weapon}` | no | bonus 1, tier 10 → 2 |
  | helm_of_awareness | 10 | `{tag: helmet}` | yes | `initiative` advantage; note: can't be surprised while not incapacitated |
  | homunculus_servant | — | `{tag: gem_100gp}` | no | `pets: {creature_ids: [homunculus_servant_legacy]}` on the feature; rules text |
  | mind_sharpener | — | `{kind: armour}`, `{tag: robes}` | yes | rules text (4 charges; reaction to turn a failed Concentration save into a success) |
  | radiant_weapon | 6 | `{kind: weapon}` | yes | bonus 1; rules text (light 30/30; 4 charges, reaction to blind an attacker, Con save) |
  | repeating_shot | — | `{kind: weapon, weapon_property: ammunition}` | yes | bonus 1; rules text (ignores Loading; makes its own ammunition) |
  | replicate_magic_item | — | `[{}]` (any) | no | repeatable; `item_choice` `item`; choice `item` `{type: item, tag: replicable_artificer, class_id: artificer_legacy}` |
  | repulsion_shield | 6 | `{kind: shield}` | yes | bonus 1; reaction "Repulsion" (4 charges, push 15 ft) |
  | resistant_armor | 6 | `{kind: armour}` | yes | options: the ten types acid, cold, fire, force, lightning, necrotic, poison, psychic, radiant, thunder; modifier `resist.{option}` set 1 |
  | returning_weapon | — | `{kind: weapon, weapon_property: thrown}` | no | bonus 1; rules text (returns to your hand) |
  | spell_refueling_ring | 6 | `{tag: ring}` | yes | action "Refuel" (recover one spell slot of 3rd level or lower, once per dawn) |

  The Armor of Tools feature is named "Infusion: Armor of Tools (UA)".
- **Homunculus.** `homunculus_servant_legacy`, modelled on `primal_companions.json`:
  - Tiny construct. Str 4, Dex 15, Con 12, Int 10, Wis 10, Cha 7. Walk 20, fly 30.
  - AC 13. HP: base 1, terms `owner.mod.int` and `owner.class_level.artificer_legacy`. PB `owner.pb`.
  - Saves dex; skills perception and stealth trained; darkvision 60.
  - Traits Evasion and Channel Magic, as text.
  - Attack "Force Strike": ranged, range 30, to hit `owner.spell_attack`, `1d4` damage plus `owner.pb` force.
- **Replicable tags.** Tag each existing item from this list with `replicable_artificer_<N>`. Step 1 found `bag_of_holding` (2), `cloak_of_protection` (10), `amulet_of_health` (14) and `ring_of_protection` (14); tag any others from the Tasha's list that exist.
  - 2: alchemy_jug, bag_of_holding, cap_of_water_breathing, goggles_of_night, rope_of_climbing, sending_stones, wand_of_magic_detection, wand_of_secrets
  - 6: boots_of_elvenkind, cloak_of_elvenkind, cloak_of_the_manta_ray, eyes_of_charming, gloves_of_thievery, lantern_of_revealing, pipes_of_haunting, ring_of_water_walking
  - 10: boots_of_striding_and_springing, boots_of_the_winterlands, bracers_of_archery, brooch_of_shielding, cloak_of_protection, eyes_of_the_eagle, gauntlets_of_ogre_power, gloves_of_missile_snaring, gloves_of_swimming_and_climbing, hat_of_disguise, headband_of_intellect, helm_of_telepathy, medallion_of_thoughts, necklace_of_adaptation, periapt_of_wound_closure, pipes_of_the_sewers, quiver_of_ehlonna, ring_of_jumping, ring_of_mind_shielding, slippers_of_spider_climbing, winged_boots
  - 14: amulet_of_health, arcane_propulsion_arm, belt_of_hill_giant_strength, boots_of_levitation, boots_of_speed, bracers_of_defense, cloak_of_the_bat, dimensional_shackles, gem_of_seeing, horn_of_blasting, ring_of_free_action, ring_of_protection, ring_of_the_ram

- [ ] **Step 1: Write the failing tests** in `artificer_infusions_test.go`.
  - `TestArtificerInfusionCounts`: the pending `infusions` picks total 4 at level 2, 6 at 6, 8 at 10, 10 at 14 and 12 at 18. Sum `Remaining` over pending choices with choice id `infusions`.
  - `TestArtificerInfusionRoster`: at level 2, `ChoiceOptions` for `artificer_legacy_infuse_item` / `infusions`:
    - offers all 17 infusions
    - `enhanced_defense` is eligible
    - `resistant_armor` is ineligible with "Artificer level 6+"
    - `arcane_propulsion_armor` is ineligible with "Artificer level 14+"
  - `TestArtificerInfusedKit`: a level 10 artificer knows enhanced_defense, enhanced_weapon, enhanced_arcane_focus and homunculus_servant, plus resistant_armor, helm_of_awareness, replicate_magic_item and repeating_shot. They have:
    - equipped scale mail tagged `infusion:resistant_armor:fire` (attuned)
    - a shield tagged `infusion:enhanced_defense`
    - a longsword tagged `infusion:enhanced_weapon`
    - a gem tagged `infusion:homunculus_servant`

    Assert:
    - no content warnings
    - AC is 2 higher than untagged
    - `fire` resistance
    - the longsword attack is +2 higher
    - the homunculus is an allowed pet, with HP 1 + 3 + 10 = 14 when added as a pet entry
    - 4 infused items within the limit of 4
  - `TestArtificerInfusionLimitBoundary`: a level 5 artificer with 3 infused items warns `infusion_over_limit`; at level 6, no warning.
  - `TestArtificerReplicate`: level 10, replicate picked with `cloak_of_protection`, an attuned cloak tagged `infusion:replicate_magic_item`: no infusion warnings, and saves +1 from the cloak.
- [ ] **Step 2: Run** `go test -run 'TestArtificerInfusion|TestArtificerReplicate|TestArtificerInfusedKit' .`. Expected: FAIL.
- [ ] **Step 3: Write the content** described above.
- [ ] **Step 4: Run** `go test ./... && go run ./cmd/contentcheck`. Expected: PASS. Contentcheck shows 0 errors and still 21 warnings.
- [ ] **Step 5: Commit** "Add the artificer's infusions".
