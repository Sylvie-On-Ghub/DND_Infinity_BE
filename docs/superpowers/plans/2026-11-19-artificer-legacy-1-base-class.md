# Artificer (Legacy) Step 1: Base Class Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Add the Artificer (Legacy) base class, levels 1–20, with its spell list and missing spells, to the `legacy-classes` pack. No subclasses or infusions yet.

**Architecture:** Mostly JSON in `content/legacy-classes/`, modelled on `paladin_legacy`. There are three small engine additions, each mirroring an existing pattern: a `tool_expertise` flag like `jack_of_all_trades`, a resource multiplier for "twice your Int modifier", and an `attuned_items` formula source.

**Tech Stack:** Go (package `character` at the repo root), JSON content, `go test`.

**Spec:** `docs/superpowers/specs/2026-11-19-artificer-legacy-design.md` (section 1, Base class)

## Global Constraints

- Work on branch `artificer-legacy`. `content/` is gitignored: commits carry Go code, tests and docs only, and the content files are verified by tests and `go run ./cmd/contentcheck`.
- The class id is `artificer_legacy` and its name `Artificer (Legacy)`. Feature ids are `artificer_legacy_<snake name>`. The spell list id is `artificer_legacy`. New spells go in `content/legacy-classes/spells/artificer_legacy_spells.json`.
- Spell descriptions are short mechanical summaries in our own words, in the style of `paladin_legacy_spells.json`. Never copy the official text.
- The class has `"subclasses": []` for now, with `subclass_level: 3`. Steps 3 and 4 add Armorer and Artillerist.
- Infuse Item (level 2) is a text-only feature in this step. Step 2 adds its choices.

## Review Focus

1. Int 8 (modifier −1): prepared spells, Flash of Genius uses and Spell-Storing uses never go below their minimums of 1, 1 and 2 (Task 4 `TestArtificerLowInt`).
2. Multiclass artificer 3 / wizard 3: the round-up applies only to the artificer's own contribution, so the caster level is 2 + 3 = 5 (Task 4 `TestArtificerMulticlassCasterLevel`).
3. Tool Expertise must not create proficiency. An untrained tool stays absent, and only trained tools become expert (Task 1 test).
4. Soul of Artifice counts only items that are attuned and equipped where attunement matters. An unattuned magic item adds nothing (Task 3 test).
5. The new spell ids must not shadow 2024 spells. A strict load with all four packs has no override warnings for the new file (Task 4 `TestArtificerSpellsLoad`).

---

### Task 1: `tool_expertise` flag

**Files:**
- Modify: `compute.go` (the target const next to `TargetJackOfAllTrades`, the valid-target list at ~line 969, and the tools loop at ~line 1330)
- Test: `compute_test.go`

**Interfaces:**
- Produces: `TargetToolExpertise = "tool_expertise"`. A `ModSet` modifier with value 1 makes every tool at `ProfTrained` count as `ProfExpert` in `Sheet.Tools`.

- [ ] **Step 1: Write the failing test** `TestToolExpertise`. Use `newChar(5, nil)` (PB 3) with `Tools: {"thieves_tools": ProfTrained}` and a `{Target: TargetToolExpertise, Kind: ModSet, Value: 1}` modifier. Assert:
  - `sh.Tools["thieves_tools"]` has Level `ProfExpert` and ProfBonus 6.
  - `"tinkers_tools"` is absent from `sh.Tools`.
  - Without the modifier, thieves' tools are `ProfTrained` with ProfBonus 3.
- [ ] **Step 2: Run** `go test -run TestToolExpertise .`. Expected: FAIL (`undefined: TargetToolExpertise`).
- [ ] **Step 3: Implement.** Add the const, register it as a valid target, and read `k.flag(ModSet, TargetToolExpertise)` where `jack` is read. In the tools loop, upgrade `ProfTrained` to `ProfExpert` when the flag is set.
- [ ] **Step 4: Run** `go test ./...`. Expected: PASS.
- [ ] **Step 5: Commit** "Add a tool expertise modifier".

### Task 2: Resource uses that multiply the ability modifier

**Files:**
- Modify: `character.go` (`Resource`), and wherever `MaxAbility` is turned into a max (find it with `grep -n MaxAbility compute.go`)
- Test: `compute_test.go`

**Interfaces:**
- Produces: `Resource.MaxMul int` with json `max_mul,omitempty`. With `MaxAbility` set, uses = `MaxMul` (default 1) × modifier + `MaxBonus`, at least `Max`.

- [ ] **Step 1: Write the failing test** `TestResourceMaxMul`. Give a feature the resource `{Name: "Stored", Max: 2, MaxAbility: Int, MaxMul: 2, Recharge: long rest}`.
  - Int 16 (+3): Max 6.
  - Int 8 (−1): Max 2.
  - With `MaxMul` 0 and Int 16: Max 3, which proves the default is 1.

  Use whatever existing test builds a resource from an ad hoc feature (`grep -n MaxAbility *_test.go`).
- [ ] **Step 2: Run** `go test -run TestResourceMaxMul .`. Expected: FAIL (unknown field `MaxMul`).
- [ ] **Step 3: Implement** the field and the multiply.
- [ ] **Step 4: Run** `go test ./...`. Expected: PASS.
- [ ] **Step 5: Commit** "Let resource uses scale with a multiple of an ability modifier".

### Task 3: `attuned_items` formula source

**Files:**
- Modify: `compute.go` (`formulaCtx`, `termValue`, and the compute order, so the attuned count is known before saves are calculated)
- Test: `compute_test.go`

**Interfaces:**
- Produces: the formula term source `"attuned_items"`, which gives the number of inventory items counted as attuned by the attunement view (`Sheet.Attunement.Attuned`).

- [ ] **Step 1: Write the failing test** `TestAttunedItemsFormula`. The character has a modifier `{Target: TargetSaveAll, Kind: ModAdd, ValueFormula: &Formula{Terms: []Term{{Source: "attuned_items"}}}}`. Use the field name `ValueFormula` as it exists on `Modifier`. Its inventory has two attunement items marked `Attuned: true` and a third that requires attunement but isn't attuned. Use or define library items the way `cloak_of_protection_test.go` does. Assert every save is 2 higher than without the modifier, and that there is no `bad formula` warning.
- [ ] **Step 2: Run** `go test -run TestAttunedItemsFormula .`. Expected: FAIL (the term is reported as bad, and saves are unchanged).
- [ ] **Step 3: Implement.** Add `attunedItems int` to `formulaCtx`, fill it from the inventory pass, and answer `"attuned_items"` in `termValue`. If the inventory currently resolves after saves, move the attunement count earlier and leave the rest of the inventory pass where it is.
- [ ] **Step 4: Run** `go test ./...`. Expected: PASS.
- [ ] **Step 5: Commit** "Add an attuned_items formula source".

### Task 4: The class, its features, spells and spell list

**Files:**
- Create: `content/legacy-classes/classes/artificer_legacy.json`
- Create: `content/legacy-classes/features/artificer_legacy.json`
- Create: `content/legacy-classes/spell_lists/artificer_legacy.json`
- Create: `content/legacy-classes/spells/artificer_legacy_spells.json`
- Test: `artificer_test.go` (new)

**Interfaces:**
- Consumes: `tool_expertise` (Task 1), `max_mul` (Task 2), `attuned_items` (Task 3).
- Produces, for steps 2–4: the class id `artificer_legacy`; the feature ids `artificer_legacy_infuse_item` (level 2) and `artificer_legacy_asi_4`/`_8`/`_12`/`_16`/`_19`; the resource ids `artificer_legacy_flash_of_genius` and `artificer_legacy_spell_storing_item`; and the test helpers `loadArtificerLib(t)` and `artificerAt(level int, sub string, sel ...Selection) Character` (Int 16, Dex 14, Con 14, everything else 10, race `human`).

**Content, exactly:**
- **Class:**
  - `hit_die` 8. Saves `con`, `int`. Armour `light`, `medium`, `shield`. Weapons `simple`.
  - Tools: `thieves_tools` and `tinkers_tools` trained. Check the tool ids against `content/example/items/gear.json`.
  - Starting choices:
    - `skills`: pick 2 from arcana, history, investigation, medicine, nature, perception, sleight_of_hand
    - `artisan_tool`: pick 1 from items tagged `artisans_tools`. Copy the filter shape of an existing tool pick, or use `"type": "tool"` with those ids in `allowed`.
  - `multiclass_prereq`: Intelligence 13.
  - `multiclass_grants`: light, medium, shield, thieves' tools, tinker's tools.
  - `feature_ids` include `artificer_legacy_starting_equipment`, which is text.
- **Spellcasting:** `ability: "int"`, `divisor: 2`, `round_up: true`, `prep: "prepared"`, `ritual: true`, `spell_list_id: "artificer_legacy"`, `prepared_formula` = `mod.int` + `class_level.artificer_legacy` div 2, and `cantrips_known` = 2 at levels 1–9, 3 at 10–13, 4 at 14–20.
- **Levels:**

  | Level | Features |
  |---|---|
  | 1 | magical_tinkering, spellcasting, firearm_proficiency |
  | 2 | infuse_item |
  | 3 | the_right_tool_for_the_job |
  | 4, 8, 12, 16, 19 | asi_N |
  | 6 | tool_expertise |
  | 7 | flash_of_genius |
  | 10 | magic_item_adept |
  | 11 | spell_storing_item |
  | 14 | magic_item_savant |
  | 18 | magic_item_master |
  | 20 | soul_of_artifice |

- **Features** (descriptions summarise the pasted rules in our own words):
  - `magical_tinkering`: action "Magical Tinkering". Mention the object limit of Int modifier (minimum 1) in the text.
  - `firearm_proficiency`: text only (optional rule, DM's call).
  - `asi_N`: copy `paladin_legacy_asi_4`.
  - `tool_expertise`: modifier `{target: "tool_expertise", kind: "set", value: 1}`.
  - `flash_of_genius`: resource `{name: "Flash of Genius", max: 1, max_ability: "int", recharge: "long_rest"}`, and reaction action "Flash of Genius".
  - `magic_item_adept`: `attunement.max` `min` 4. Use kind `min`, as the rogue's Use Magic Device does.
  - `spell_storing_item`:
    - resource `{name: "Spell-Storing Item", max: 2, max_ability: "int", max_mul: 2, recharge: "long_rest"}`
    - choice `stored_spell`: pick 1, `type: "spell"`, `allowed` = the 1st- and 2nd-level spells on the list with a casting time of 1 action (read them off the spell files)
    - action "Use Spell-Storing Item"
  - `magic_item_savant`: `attunement.max` `min` 5. `magic_item_master`: `attunement.max` `min` 6.
  - `soul_of_artifice`: `save.all` add, with `value_formula` `{terms: [{source: "attuned_items"}]}`, plus reaction action "Cheat Death" in text. Use the field name as `Modifier` defines it in JSON.
- **Spell list** (Tasha's): every id listed in the spec, existing and new.
  - Cantrips: acid_splash, booming_blade, create_bonfire, dancing_lights, fire_bolt, frostbite, green_flame_blade, guidance, light, lightning_lure, mage_hand, magic_stone, mending, message, poison_spray, prestidigitation, ray_of_frost, resistance, shocking_grasp, spare_the_dying, sword_burst, thorn_whip, thunderclap.
  - 1st: absorb_elements, alarm, catapult, cure_wounds, detect_magic, disguise_self, expeditious_retreat, faerie_fire, false_life, feather_fall, grease, identify, jump, longstrider, purify_food_and_drink, sanctuary, snare, tashas_caustic_brew.
  - 2nd: aid, alter_self, arcane_lock, blur, continual_flame, darkvision, enhance_ability, enlarge_reduce, heat_metal, invisibility, lesser_restoration, levitate, magic_mouth, magic_weapon, protection_from_poison, pyrotechnics, rope_trick, see_invisibility, skywrite, spider_climb, web.
  - 3rd: blink, catnap, create_food_and_water, dispel_magic, elemental_weapon, flame_arrows, fly, glyph_of_warding, haste, intellect_fortress, protection_from_energy, revivify, tiny_servant, water_breathing, water_walk.
  - 4th: arcane_eye, elemental_bane, fabricate, freedom_of_movement, leomunds_secret_chest, mordenkainens_faithful_hound, mordenkainens_private_sanctum, otilukes_resilient_sphere, stone_shape, stoneskin, summon_construct.
  - 5th: animate_objects, bigbys_hand, creation, greater_restoration, skill_empowerment, transmute_rock, wall_of_stone.

  Before adding any of the 28 new spells, search all packs by name (not just id) for a 2024 version, such as "Secret Chest" or "Resilient Sphere". If one exists, use its id on the list and don't add the spell.
- **New spells file:** booming_blade, create_bonfire, frostbite, lightning_lure, magic_stone, sword_burst, absorb_elements, catapult, snare, tashas_caustic_brew, arcane_lock, pyrotechnics, rope_trick, skywrite, catnap, flame_arrows, intellect_fortress, tiny_servant, elemental_bane, fabricate, leomunds_secret_chest, mordenkainens_faithful_hound, mordenkainens_private_sanctum, otilukes_resilient_sphere, summon_construct, skill_empowerment, transmute_rock, passwall. Fill in level, school, casting time, range, components, duration and concentration correctly, and add save/attack fields where the shape supports them.

- [ ] **Step 1: Write the failing tests** in `artificer_test.go`, following `paladin_test.go`.
  - `loadArtificerLib` loads the same four packs as `loadPaladinLib`.
  - `TestArtificerBasics`:
    - the class name is "Artificer (Legacy)"
    - level 1: no content warnings, Con and Int saves only, armour light/medium/shield, weapons simple
    - thieves' and tinker's tools are trained
    - the skills choice offers 7 options, and the artisan tool choice exists
    - the starting equipment feature is present
  - `TestArtificerTable`: slots by level, from the pasted table:

    ```
    {2},{2},{3},{3},{4,2},{4,2},{4,3},{4,3},{4,3,2},{4,3,2},
    {4,3,3},{4,3,3},{4,3,3,1},{4,3,3,1},{4,3,3,2},{4,3,3,2},
    {4,3,3,3,1},{4,3,3,3,1},{4,3,3,3,2},{4,3,3,3,2}
    ```

    Cantrips known 2 at level 1, 3 at 10, 4 at 14. Prepared count with Int 16: 3 + level/2, so 3 at level 1 and 8 at 10. Read these from the artificer's spell source view, as `paladinSource` does.
  - `TestArtificerSpellsLoad`: the list has 95 spells and every id resolves. The new file adds no `overrides the spell` warning. Spot-check that `tashas_caustic_brew` is level 1 and `catnap` is level 3.
  - `TestArtificerFeatures`:
    - level 6: tool expertise. Thieves' tools are expert (PB 3, so ProfBonus 6).
    - level 7: Flash of Genius resource max 3.
    - attunement max: 4 at level 10, 5 at 14, 6 at 18, 3 at level 9.
    - level 11: Spell-Storing resource max 6, and the stored-spell choice includes `magic_weapon` but not `fly`.
    - level 20 with two attuned items: saves +2 over level 19 (the PB is the same at 19 and 20).
  - `TestArtificerLowInt`: Int 8.
    - Level 11: prepared count 4 (−1 + 5), Flash of Genius 1, Spell-Storing 2.
    - Level 1: prepared count 1, not −1. If the engine doesn't floor `prepared_formula` at 1, add that floor in Go for prepared casters, with this test as its proof, and record a ruling.
  - `TestArtificerMulticlassCasterLevel`: artificer 3 / wizard 3 has `CasterLevel` 5.
- [ ] **Step 2: Run** `go test -run TestArtificer .`. Expected: FAIL (`class artificer_legacy` not found).
- [ ] **Step 3: Write the four content files** described above.
- [ ] **Step 4: Run** `go test ./... && go run ./cmd/contentcheck`. Expected: PASS. Contentcheck shows 0 errors and no new warnings mentioning `artificer`.
- [ ] **Step 5: Commit** `artificer_test.go`, the spec and this plan: "Add the legacy Artificer base class".
