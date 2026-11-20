# Artificer (Legacy) Step 4: Artillerist Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Add the Artillerist specialist (levels 3–20) to the legacy Artificer. Its three Eldritch Cannons are pets whose damage rises at artificer level 9, and Detonate appears from level 9.

**Architecture:** Mostly content: a second subclass, its features and three cannon creatures. There is one engine addition to creature attacks. An attack can:
- read a level from a term source, which can gate it (`min_level`) and pick its dice (`dice_tiers`);
- be a saving throw instead of an attack roll (`save` plus a `save_dc` formula), shown on the pet's attack view.

The save DC in descriptions already works through the `{owner.spell_save_dc}` placeholder.

**Tech Stack:** Go (package `character` at the repo root), JSON content, `go test`.

**Spec:** `docs/superpowers/specs/2026-11-19-artificer-legacy-design.md` (section 4, Artillerist)

## Global Constraints

- Work on branch `artificer-legacy`, which has steps 1–3. `content/` is gitignored; commits carry Go and tests.
- The subclass id is `artillerist` and its name "Artillerist". Feature ids are `artillerist_legacy_<snake name>`. The creature ids are `eldritch_cannon_flamethrower`, `eldritch_cannon_force_ballista` and `eldritch_cannon_protector`, all tagged `eldritch_cannon`.
- Rules are Tasha's (2020), not the 2024 version. Text is short summaries in our own words.
- Existing creatures and pets behave exactly as before. The new fields are optional, and every current creature leaves them unset.

## Review Focus

1. **Level 8 to 9:** cannon damage goes 2d8 → 3d8 for Flamethrower and Force Ballista; Protector stays 1d8 + Int, since Explosive Cannon raises damage rolls and temporary hit points aren't damage (Task 2 `TestEldritchCannonScaling`).
2. **Multiclassing:** the cannon's dice and HP read the artificer level, not total level. An artificer 8 / wizard 4 still has 2d8 and 40 HP (Task 2 `TestEldritchCannonMulticlass`).
3. **Detonate** is absent at artificer 8 and present at 9, with the owner's spell save DC (Task 2 `TestEldritchCannonScaling`).
4. **Save attacks** show a DC and type, not a misleading "+0 to hit" (Task 1 `TestCreatureSaveAttack`).
5. **A cannon without a source:** if the character isn't an Artillerist, the pet still renders, with the usual warnings for missing spellcasting. Nothing new to test; the reviewer checks it.

---

### Task 1: Level-aware and save-based creature attacks

**Files:** `character.go` (`CreatureAttack`, `PetAttackView`), `pets.go` (the attack loop, about line 162), `loader.go` (creature validation), `pets_test.go`

**Interfaces:**
- Produces, on `CreatureAttack`:
  - `LevelSource string`, json `level_source,omitempty`: a creature term source, such as `owner.class_level.artificer_legacy`.
  - `MinLevel int`, json `min_level,omitempty`: with `LevelSource`, the attack is left off the view below this level.
  - `DiceTiers []DiceTier`, json `dice_tiers,omitempty`: with `LevelSource`, the highest tier at or below the level replaces `DamageDice`.
  - `Save Ability`, json `save,omitempty`.
  - `SaveDC *Formula`, json `save_dc,omitempty`: when `Save` is set, the attack is a saving throw.
- Produces, on `PetAttackView`: `Save Ability` (json `save,omitempty`) and `SaveDC int` (json `save_dc,omitempty`). For a save attack, `ToHit` is 0 and `Save`/`SaveDC` are filled in.
- The loader:
  - checks `level_source` and `save_dc` terms with the creature term rules
  - errors when `min_level` or `dice_tiers` is set without `level_source`
  - errors when `save` isn't an ability, or is set without `save_dc`

- [ ] **Step 1: Write the failing tests** in `pets_test.go`, with a pack in the style of the existing pet tests: a class `owner` with spellcasting, and a feature granting `pets: {creature_ids: [turret]}`. The turret has:
  - `zap`: to hit `owner.spell_attack`, `1d8` force, `level_source` `owner.class_level.owner`, `dice_tiers` `[{9, "2d8"}]`
  - `boom`: `save` dex, `save_dc` `owner.spell_save_dc`, `2d8` fire, `level_source` `owner.class_level.owner`, `min_level` 9

  Tests:
  - `TestCreatureLevelAttacks`:
    - owner level 8: zap's damage starts "1d8" and boom is absent
    - level 9: zap starts "2d8" and boom is present
  - `TestCreatureSaveAttack`: at 9, boom's view has `Save == Dex`, `SaveDC` = the owner's class source `SaveDC`, and `ToHit == 0`.
  - `TestCreatureAttackLoader`: three packs that fail to load:
    - `min_level` without `level_source`
    - `save: "luck"`
    - `save` without `save_dc`
- [ ] **Step 2: Run** `go test -run 'TestCreatureLevelAttacks|TestCreatureSaveAttack|TestCreatureAttackLoader' .`. Expected: FAIL (unknown fields).
- [ ] **Step 3: Implement.** In `petView`, evaluate `LevelSource` with the same `eval` the stat block uses, then skip, pick dice or fill the save fields.
- [ ] **Step 4: Run** `go test ./...`. Expected: PASS.
- [ ] **Step 5: Commit** "Let creature attacks scale with the owner's level, and use saving throws".

### Task 2: The Artillerist content

**Files:**
- `content/legacy-classes/classes/artificer_legacy.json` (the second subclass)
- `content/legacy-classes/features/artificer_legacy_artillerist.json` (new)
- `content/legacy-classes/creatures/artificer_legacy.json` (the three cannons, next to the homunculus)
- `artillerist_test.go` (new)

**Interfaces:**
- Consumes: Task 1's fields and step 1's `artificerAt`.

**Content, exactly:**
- **Subclass** `{id: artillerist, name: Artillerist}`. Levels:

  | Level | Features |
  |---|---|
  | 3 | tool_proficiency, artillerist_spells, eldritch_cannon |
  | 5 | arcane_firearm |
  | 9 | explosive_cannon |
  | 15 | fortified_position |

  `granted_spells`:
  - 3: shield, thunderwave
  - 5: scorching_ray, shatter
  - 9: fireball, wind_wall
  - 13: ice_storm, wall_of_fire
  - 17: cone_of_cold, wall_of_force
- **Features:**
  - `tool_proficiency`: grants `tools: {woodcarvers_tools: trained}`. The text says you pick another artisan's tool if you already have woodcarver's tools, and add it by hand, as the Armorer does.
  - `artillerist_spells`: text.
  - `eldritch_cannon`:
    - `pets: {tags: [eldritch_cannon]}`
    - resource `{name: "Eldritch Cannon", max: 1, recharge: long_rest}`
    - actions: "Create Eldritch Cannon" (action; with woodcarver's or smith's tools in hand; or spend a spell slot of 1st level or higher; lasts 1 hour; one at a time until level 15) and "Activate Cannon" (bonus action, within 60 feet)
  - `arcane_firearm`: modifier `damage.spell` note "Arcane Firearm: add 1d8 to one damage roll of an artificer spell cast through your arcane firearm."
  - `explosive_cannon`: text (+1d8 to cannon damage; the Detonate action). The numbers live on the cannons.
  - `fortified_position`:
    - text
    - an `ac` note "Fortified Position: you and allies have half cover (+2 AC and Dexterity saves) within 10 feet of a cannon"
    - a `save.dex` note with the same text
    - the two-cannon rule in the description
- **Cannons**, shared by all three:
  - Small object (`type: "object"`), AC 18, HP `5 × owner.class_level.artificer_legacy` (`terms: [{source: owner.class_level.artificer_legacy, mul: 5}]`)
  - PB `owner.pb`, all abilities 10, walk 15, climb 15
  - immunities poison and psychic
  - a trait "Eldritch Cannon": a magical object that vanishes at 0 HP or after an hour, mends with Mending, and acts only when activated
  - each has a Detonate attack: `type` action, `save` dex, `save_dc` `owner.spell_save_dc`, `3d8` force, `level_source` `owner.class_level.artificer_legacy`, `min_level` 9, with the description "Your action: the cannon explodes; each creature within 20 feet makes a Dexterity save (DC {owner.spell_save_dc}), taking the damage on a failure or half on a success. The cannon is destroyed."
- **Activations:**
  - **Flamethrower:** attack "Flamethrower", bonus action, `save` dex, `save_dc` `owner.spell_save_dc`, `2d8` fire, `dice_tiers` `[{9, "3d8"}]`, `level_source` the artificer level, and the description "15-foot cone; half damage on a success; ignites unattended flammable objects."
  - **Force Ballista:** attack "Force Ballista", bonus action, ranged, range 120, to hit `owner.spell_attack`, `2d8` force (tier 9 → `3d8`), with the description "On a hit, the target is pushed up to 5 feet away."
  - **Protector:** a non-attack `actions` entry "Protector", bonus action: "The cannon and each creature you choose within 10 feet gain 1d8 + your Intelligence modifier temporary hit points."

- [ ] **Step 1: Write the failing tests** in `artillerist_test.go`.
  - Helper `artilleristAt(level int, cannon string) Character`: `artificerAt(level, "artillerist")` with a pet `{ID: "c", CreatureID: cannon, SourceID: "artillerist_legacy_eldritch_cannon", Status: active, CurrentHP: 5 * level}`.
  - `TestArtilleristBasics`: level 3:
    - no content warnings
    - woodcarver's tools trained
    - shield and thunderwave granted
    - fireball not granted until 9
    - an Eldritch Cannon resource of 1
    - `PetSources` lists `artillerist_legacy_eldritch_cannon` with three allowed creatures
  - `TestEldritchCannonStats`: level 3 force ballista:
    - AC 18, max HP 15
    - attack "Force Ballista" with to-hit = the class source's `AttackBonus` (5) and damage "2d8 force"
    - immunities include poison and psychic
  - `TestEldritchCannonScaling`:
    - level 8 flamethrower: "Flamethrower" `Save == Dex`, `SaveDC` 14 (8 + PB 3 + Int 3), damage starting "2d8"; no "Detonate"
    - level 9: damage starts "3d8", and "Detonate" is present with `SaveDC` 15 (PB 4) and damage "3d8 force"
    - protector at 9 has the "Protector" action
  - `TestEldritchCannonMulticlass`: artificer 8 / wizard 4 flamethrower: damage starts "2d8", max HP 40, no Detonate.
  - `TestArtilleristLaterFeatures`:
    - level 5 has a note containing "Arcane Firearm"
    - level 15 has notes containing "Fortified Position"
    - level 14 lacks them
- [ ] **Step 2: Run** `go test -run 'TestArtillerist|TestEldritchCannon' .`. Expected: FAIL (subclass `artillerist` unknown).
- [ ] **Step 3: Write the content.**
- [ ] **Step 4: Run** `go test ./... && go run ./cmd/contentcheck`. Expected: PASS. Contentcheck shows 0 errors and still 21 warnings.
- [ ] **Step 5: Commit** "Add the Artillerist specialist".
