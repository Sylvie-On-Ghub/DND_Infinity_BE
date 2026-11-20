# Artificer (Legacy) Step 3: Armorer Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Add the Armorer specialist (levels 3–20) to the legacy Artificer, with Guardian and Infiltrator armour models, model weapons that attack with Int, and Armor Modifications (four infusions on the armour).

**Architecture:** Mostly content: a subclass in `classes/artificer_legacy.json` and its features. There are three engine additions:
- resource uses equal to the proficiency bonus;
- an `armor_weapon` flag on feature attacks, which marks the model's weapon;
- an `armor_modifications` flag that lets the worn armour hold one infusion per part (chest, boots, helmet, weapon), with the limit and attunement rules this needs.

**Tech Stack:** Go (package `character` at the repo root), JSON content, `go test`.

**Spec:** `docs/superpowers/specs/2026-11-19-artificer-legacy-design.md` (section 3, Armorer)

## Global Constraints

- Work on branch `artificer-legacy`, which has steps 1 and 2. `content/` is gitignored; commits carry Go and tests.
- The subclass id is `armorer` and its name "Armorer". Feature ids are `armorer_legacy_<snake name>`.
- Put `subclass_level: 3` back on the class (it was removed in step 1 because there were no subclasses).
- Armor Model changes by editing the selection. It is not a form, because forms end on a Long Rest.
- Rules text is short summaries in our own words.
- Existing infusion behaviour without Armor Modifications is unchanged: one infusion per item, and armour can't take boots, helmet or weapon infusions.

## Review Focus

1. **Enhanced Weapon on armour** must not add AC. Its bonus goes to the model weapon's attack and damage only (Task 2 `TestArmorModsWeaponSlot`).
2. **The limit's +2 is only for the armour.** At level 9 the limit is 4: with 4 infusions on other items plus 2 on the armour the sheet is fine; with 5 on other items it warns (Task 2 `TestArmorModsLimit`).
3. **Attunement on the armour:** each infusion on the armour that needs attunement uses its own attunement slot, so the attunement count isn't silently low (Task 2 `TestArmorModsAttunement`).
4. **Before level 9**, the armour still takes one infusion, and a boots infusion on it still warns `infusion_bad_item` (Task 2 `TestArmorModsOff`).
5. **Multiclassing and Defensive Field:** its uses follow the proficiency bonus (total level), not the artificer level. An artificer 3 / fighter 2 at total level 5 has 3 uses (Task 1 `TestResourceMaxPB`).

---

### Task 1: Resource uses equal to the proficiency bonus

**Files:** `character.go` (`Resource`), `compute.go` (the resource loop, next to `MaxMul`), `compute_test.go`

**Interfaces:**
- Produces: `Resource.MaxPB bool`, json `max_pb,omitempty`. Uses = PB, at least `Max`. If `MaxAbility` is also set, the higher of the two counts.

- [ ] **Step 1: Write the failing test** `TestResourceMaxPB`.
  - A feature `f` with resource `{Name: "Field", Max: 1, MaxPB: true, Recharge: long rest}`.
  - Level 4: 2 uses. Level 5: 3 uses.
  - A test class 3 / second test class 2 (total 5): 3 uses.
- [ ] **Step 2: Run** `go test -run TestResourceMaxPB .`. Expected: FAIL (unknown field `MaxPB`).
- [ ] **Step 3: Implement.**
- [ ] **Step 4: Run** `go test ./...`. Expected: PASS.
- [ ] **Step 5: Commit** "Let resource uses equal the proficiency bonus".

### Task 2: Armor Modifications and the model weapon

**Files:** `character.go` (`Action.ArmorWeapon`), `infusions.go`, `inventory.go` (attunement count), `compute.go` (`featureAttacks`; build the ctx flag; the new targets), `infusions_test.go`

**Interfaces:**
- Consumes: step 2's `infusionCtx`, `applyInfusions`, `infusionWarnings` and `Infusion.matches`.
- Produces:
  - `TargetArmorModifications = "armor_modifications"`: a `ModSet` flag, registered as a valid target.
  - `TargetArmorWeaponMagic = "armor_weapon.magic"`: an add target holding the model weapon's magic bonus. Register it as valid.
  - `Action.ArmorWeapon bool`, json `armor_weapon,omitempty`. A feature attack with this set is built with `magic = k.sum(TargetArmorWeaponMagic)`, so the bonus applies to hit and damage.
  - `infusionCtx.armorMods bool`, set from the gathered modifiers (`ModSet` on `armor_modifications`) before inventory is resolved.
  - `func armorSlot(d Infusion, armour Item) string`. It returns the first slot that matches, in the order `"chest"` (matches the armour itself), `"boots"` (matches `Item{Kind: other, Tags: [boots]}`), `"helmet"` (`Item{Kind: other, Tags: [helmet]}`) and `"weapon"` (`Item{Kind: weapon, Weapon: &WeaponStats{Category: "simple"}}`), or `""` if none.

**Rules when `armorMods` is on and the entry is armour:**
- **Effects:**
  - Each infusion tag is applied for its slot.
  - A `"weapon"` slot's bonus becomes an `add` modifier on `armor_weapon.magic` (source `infusion:<id>`), never AC. Its modifiers and actions apply as usual.
  - Chest, boots and helmet infusions apply as on any item.
- **Warnings:**
  - Up to 4 tags, one per slot. Two tags in the same slot, or a fifth tag, warn `infusion_duplicate`.
  - A tag that fits no slot warns `infusion_bad_item`.
  - The plain "item with two infusions" duplicate warning doesn't apply to such an entry.
- **Limit:** let `onArmour` be the tags on the first equipped armour entry and `off` all the others. It warns `infusion_over_limit` when `off > limit` or `off + onArmour > limit + 2`.
- **Attunement:** in the attunement view's count, an attuned armour entry under Armor Modifications counts once per infusion on it that requires attunement, and at least 1.

- [ ] **Step 1: Write the failing tests** in `infusions_test.go`.
  - Extend the pack with:
    - feature `armor_mods`: modifier `armor_modifications` set 1
    - feature `model`: action `{name: "Thunder Gauntlets", type: action, is_attack: true, armor_weapon: true, attack: {ability: int, damage_dice: 1d8, damage_type: thunder, range_normal: 5}}`
    - infusions `inf_boots` (id `boots_of_the_winding_path`, items `[{tag: boots}]`, requires attunement, an action) and `inf_helm` (id `helm_of_awareness`, items `[{tag: helmet}]`, requires attunement, `initiative` advantage)
    - items `boots` and `helmet`, tagged as their names
  - Tests:
    - `TestArmorModsWeaponSlot`: at art 10 with `armor_mods`, `model` and `inf_wpn`, scale mail tagged `infusion:enhanced_weapon`:
      - AC is the same as untagged scale mail
      - Thunder Gauntlets' to hit and damage bonus are both 2 higher than without the tag
      - no `infusion_bad_item`
    - `TestArmorModsFourSlots`: scale mail tagged with `enhanced_defense`, `boots_of_the_winding_path`, `helm_of_awareness` and `enhanced_weapon`, attuned, at art 10:
      - none of the infusion warnings
      - AC +2 and initiative advantage
    - Duplicates, in the same test: adding `resistant_armor:fire` (a second chest) warns `infusion_duplicate`, and so does a fifth tag.
    - `TestArmorModsLimit`, at art 9 (limit 4):
      - 4 tagged other items plus armour with 2 tags: no `infusion_over_limit`
      - 5 tagged other items plus armour with 1: warns
    - `TestArmorModsAttunement`: attuned scale mail with `boots_of_the_winding_path` and `helm_of_awareness` makes `sh.Attunement.Attuned == 2`.
    - `TestArmorModsOff`: without `armor_mods`:
      - scale mail tagged `boots_of_the_winding_path` warns `infusion_bad_item`
      - two tags on it warn `infusion_duplicate`
      - `enhanced_weapon` on it warns `infusion_bad_item`
- [ ] **Step 2: Run** `go test -run TestArmorMods .`. Expected: FAIL (an unknown field, or the wrong AC).
- [ ] **Step 3: Implement.** `applyInfusions` needs to know whether this is an armour entry under Armor Modifications: it is when `inf.armorMods` and `it.Kind == ItemArmour`.
- [ ] **Step 4: Run** `go test ./...`. Expected: PASS. Step 2's infusion tests are unchanged.
- [ ] **Step 5: Commit** "Let Armorer armour carry four infusions".

### Task 3: The Armorer content

**Files:** `content/legacy-classes/classes/artificer_legacy.json` (subclass, `subclass_level`), `content/legacy-classes/features/artificer_legacy_armorer.json` (new), `armorer_test.go` (new)

**Interfaces:**
- Consumes: `max_pb` (Task 1), `armor_weapon` and `armor_modifications` (Task 2), and step 1's `artificerAt(level, sub, sel...)`.

**Content, exactly:**
- **Subclass** `{id: armorer, name: Armorer}`. Levels:

  | Level | Features |
  |---|---|
  | 3 | tools_of_the_trade, armorer_spells, arcane_armor, armor_model |
  | 5 | extra_attack |
  | 9 | armor_modifications |
  | 15 | perfected_armor |

  `granted_spells`:
  - 3: magic_missile, thunderwave
  - 5: mirror_image, shatter
  - 9: hypnotic_pattern, lightning_bolt
  - 13: fire_shield, greater_invisibility
  - 17: passwall, wall_of_force
- **Features:**
  - `tools_of_the_trade`: grants `armour_profs: [heavy]` and `tools: {smiths_tools: trained}`. The text says you pick another artisan's tool if you already have smith's tools, and add it by hand.
  - `armorer_spells`: text.
  - `arcane_armor`: action "Arcane Armor" (text: turn worn armour into arcane armour; it covers you fully, can't be removed against your will, ignores Strength requirements, and serves as a focus).
  - `armor_model`: choice `model`, pick 1, options:
    - `guardian`, granting feature `armorer_legacy_guardian`
    - `infiltrator`, granting feature `armorer_legacy_infiltrator`
  - `guardian`:
    - action Thunder Gauntlets: `is_attack`, `armor_weapon`, attack `{ability: int, damage_dice: 1d8, damage_type: thunder, range_normal: 5}`, with the description "On a hit, the target has Disadvantage on attacks against anyone but you until the start of your next turn."
    - bonus action Defensive Field ("gain temporary hit points equal to your artificer level; lost when you doff the armour"), with resource `{name: "Defensive Field", max: 1, max_pb: true, recharge: long_rest}`
    - Magnetic Pull (level 15) is its own feature, `perfected_guardian`, since a feature has one resource.
  - `infiltrator`:
    - action Lightning Launcher: `is_attack`, `armor_weapon`, attack `{ability: int, damage_dice: 1d6, damage_type: lightning, ranged: true, range_normal: 90, range_long: 300}`, with the description "Once on each of your turns when you hit with it, you can deal an extra 1d6 lightning damage."
    - modifiers `speed.walk` add 5 (Powered Steps) and `skill.stealth` advantage (Dampening Field)
  - `extra_attack`: copy `paladin_legacy_extra_attack`.
  - `armor_modifications`: modifier `armor_modifications` set 1. The text explains the four parts and the +2 limit, with the tag example "add up to four infusion tags to the armour: one for the chest, boots, helmet and weapon".
  - `perfected_armor` (level 15): text, plus choice `model`, pick 1, prompt "Choose your armour model's Perfected Armor". Options:
    - `guardian`, granting `armorer_legacy_perfected_guardian`
    - `infiltrator`, granting `armorer_legacy_perfected_infiltrator`

    The player picks it again at 15, so the sheet only shows the upgrade they have.
  - `perfected_guardian`:
    - prerequisite `{description: "Guardian model", target: "feature.armorer_legacy_guardian", min: 1}`, so a mismatch with the level 3 pick warns `prereq_unmet`
    - reaction "Magnetic Pull": pull a Huge or smaller creature that ends its turn within 30 feet up to 25 feet toward you (Strength save against your spell DC), then make a melee attack if it ends within 5 feet
    - resource `{name: "Magnetic Pull", max: 1, max_pb: true, recharge: long_rest}`
  - `perfected_infiltrator`:
    - prerequisite `{description: "Infiltrator model", target: "feature.armorer_legacy_infiltrator", min: 1}`
    - a note on `attack.ranged`: "Perfected Armor: a creature hit by your Lightning Launcher glimmers until the start of your next turn; it has Disadvantage on attacks against you, and the next attack against it has Advantage and deals an extra 1d6 lightning on a hit."

- [ ] **Step 1: Write the failing tests** in `armorer_test.go`.
  - Helper `armorerAt(level int, model string, sel ...Selection) Character`: `artificerAt(level, "armorer", sel...)` plus the selection `{FeatureID: "armorer_legacy_armor_model", ChoiceID: "model", Picked: [model]}`.
  - `TestArmorerBasics`: level 3 guardian:
    - no content warnings
    - `heavy` in `ArmourProfs`, `smiths_tools` trained
    - magic_missile and thunderwave are granted spells, mirror_image isn't until level 5, and wall_of_force arrives at 17
  - `TestArmorerGuardian`: level 3:
    - an attack "Thunder Gauntlets" with to-hit PB + Int (2 + 3 = 5), damage "1d8+3 thunder", proficient
    - Defensive Field resource 2 at level 3 and 4 at level 13
  - `TestArmorerInfiltrator`:
    - "Lightning Launcher" to-hit 5, range 90/300
    - walking speed 35 for a human (30 + 5)
    - Stealth has advantage, and wearing scale mail cancels it to neither
  - `TestArmorerExtraAttack`: the level 5 feature is present, level 4 lacks it.
  - `TestArmorerArmorModifications`: a level 10 guardian knows enhanced_defense, enhanced_weapon, helm_of_awareness and boots_of_the_winding_path. Attuned scale mail is tagged enhanced_defense, helm_of_awareness and boots_of_the_winding_path, and a longsword is tagged enhanced_weapon (one infusion goes on one item).
    - no content warnings
    - AC is 2 over plain scale mail
    - initiative advantage
    - the longsword is +2
    - Thunder Gauntlets is unchanged (no weapon infusion on the armour)
  - `TestArmorerWeaponInfusion`: level 10 guardian, scale mail tagged `infusion:enhanced_weapon`: Thunder Gauntlets to-hit is 2 higher than untagged, and AC is unchanged.
  - `TestArmorerPerfected`:
    - level 15 has a pending `model` choice on `armorer_legacy_perfected_armor`, and level 14 doesn't have the feature
    - a level 15 guardian who picks `guardian` there has a Magnetic Pull resource of 5 and the reaction, and no Lightning Launcher note
    - a level 15 infiltrator who picks `infiltrator` has the note and no Magnetic Pull
    - a guardian who picks `infiltrator` at 15 warns `prereq_unmet`
- [ ] **Step 2: Run** `go test -run TestArmorer .`. Expected: FAIL (subclass `armorer` unknown).
- [ ] **Step 3: Write the content.**
- [ ] **Step 4: Run** `go test ./... && go run ./cmd/contentcheck`. Expected: PASS. Contentcheck shows 0 errors and still 21 warnings.
- [ ] **Step 5: Commit** "Add the Armorer specialist".
