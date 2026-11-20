# Artificer (Legacy) Step 5: Replicable Magic Items Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Add the 46 Replicate Magic Item items missing from the content, so all 50 Tasha's (2020) replicable items can be picked and carried with working numbers.

**Architecture:** Content only; the engine already has everything these items need:
- **Item fields:** `modifiers` (with `requires`), `actions` and `spells` (a `SpellGrant` with an optional charge `resource`).
- **Targets:** `ability.*` min, `sense.*` add, `speed.*` min, `resist.*`, `skill.*`, notes.

A scratchpad generator `gen_items.py` writes the items into `content/example/items/magic.json`, next to the four already there, each tagged `replicable_artificer_<N>`. The Replicate pick from step 2 finds them by tag.

**Tech Stack:** JSON content, Go tests, `go test`, `go run ./cmd/contentcheck`.

**Spec:** `docs/superpowers/specs/2026-11-19-artificer-legacy-design.md` (section 2, Replicate Magic Item; Order of work, step 5)

## Global Constraints

- Work on branch `artificer-legacy`. `content/` is gitignored; commits carry the tests.
- Rules are the 2014 DMG / Tasha's (2020) versions. Descriptions are short summaries in our own words.
- Item ids are the snake_case names used by `gen_infusions.py`'s `LEVELS` table (below). Each new item has exactly one `replicable_artificer_<N>` tag, `kind: "other"`, a `rarity`, and `source_id` on every modifier equal to the item id, as the existing magic items do.
- Existing items, including the four already tagged, are unchanged. Rerunning `gen_infusions.py` afterwards leaves `magic.json` byte-identical.
- A rule the engine can't express exactly becomes a note or an action, never an approximate number.

## Review Focus

1. **Attunement:** an attunement item worn but not attuned gives none of its numbers (Task 1 `TestReplicableItemNumbers`, bracers unattuned).
2. **Bracers of Defense in armour or with a shield** give no AC (Task 2 `TestReplicableItemNumbers`).
3. **Goggles of Night on a race with darkvision** add 60 feet to it, not replace it (Task 1 `TestReplicableItemNumbers`, dwarf).
4. **Score-setting items don't lower a higher score:** Gauntlets of Ogre Power on Str 20 stays 20 (Task 2).
5. **Bought, not replicated:** the same items worn without an infusion tag work with no warnings (Task 2, the non-artificer check).

---

### Task 1: The level 2 and 6 items, and the test harness

**Files:**
- `.../scratchpad/gen_items.py` (new, not committed). It loads `magic.json`, replaces entries by id, appends new ones and writes the file back.
- `content/example/items/magic.json`
- `artificer_replicate_test.go` (new)

**Items.** "att." means `requires_attunement: true`. All level 2 and 6 items are uncommon.

| Lvl | id | att. | Mechanics |
|---|---|---|---|
| 2 | alchemy_jug | | action "Pour" (choose a liquid; amounts in the description) |
| 2 | cap_of_water_breathing | | action "Water Breathing" (underwater, speak the command: an air bubble round your head) |
| 2 | goggles_of_night | | `sense.darkvision` add 60 |
| 2 | rope_of_climbing | | action "Command Rope" |
| 2 | sending_stones | | spells `[sending]`, resource `{name: "Sending Stones", max: 1, recharge: dawn}` |
| 2 | wand_of_magic_detection | | spells `[detect_magic]`, resource `{name: "Wand of Magic Detection Charges", max: 3, recharge: dawn}` (1d3 back in the text) |
| 2 | wand_of_secrets | | action "Detect Secrets" (1 charge of 3: nearest secret door or trap within 30 feet) |
| 6 | boots_of_elvenkind | | `skill.stealth` note: advantage on Stealth to move silently |
| 6 | cloak_of_elvenkind | att. | `skill.stealth` note (advantage to hide, Perception to see you at disadvantage), action "Raise Hood" |
| 6 | cloak_of_the_manta_ray | | `speed.swim` min 60, and a note "breathe underwater with the hood up" |
| 6 | eyes_of_charming | att. | spells `[charm_person]`, resource 3 charges, dawn; the text gives save DC 13 |
| 6 | gloves_of_thievery | | `skill.sleight_of_hand` add 5, and a `check.dex` note "+5 to pick locks" |
| 6 | lantern_of_revealing | | action "Reveal" (invisible creatures and objects in its bright light are visible) |
| 6 | pipes_of_haunting | | action "Haunting Melody" (1 charge of 3: Wis DC 15 or Frightened for 1 minute, within 30 feet) |
| 6 | ring_of_water_walking | | `speed.walk` note "walk on liquid as if solid ground" |

*Ruling:* Pipes of Haunting need proficiency with wind instruments to use. The engine has no such gate, so the text says it.

- [ ] **Step 1: Write the failing tests** in `artificer_replicate_test.go`.
  - Helper `replicableEligible(t, lib, level) int`: the eligible options of `artificer_legacy_infusion_replicate_magic_item@artificer_legacy_infuse_item:infusions` / `item` for `artificerAt(level, "", knowing("replicate_magic_item", ...)...)`, via `ChoiceOptions`.
  - `TestReplicableRoster`: eligible counts 8 at level 2 and 16 at level 6. Every option names a library item with a non-empty description and rarity.
  - `TestReplicableItemNumbers` (a level 6 artificer; add rows for each item as its task lands):
    - goggles of night on a human: darkvision 60
    - goggles on a dwarf (`RaceID: "dwarf"`, whose 2024 race gives darkvision 120): darkvision 180
    - gloves of thievery: Sleight of Hand +5 over the bare sheet
    - cloak of the manta ray: swim 60
    - wand of magic detection: `detect_magic` in an `item:wand_of_magic_detection` spell source, with a resource of 3
    - no content warnings with each item worn (and attuned where it needs it)
- [ ] **Step 2: Run** `go test -run 'TestReplicable' .`. Expected: FAIL (count 1 at level 2, 1 at level 6: bag of holding only).
- [ ] **Step 3: Write `gen_items.py`** with the level 2 and 6 rows, run it, then rerun `gen_infusions.py` and check `magic.json` is unchanged by it.
- [ ] **Step 4: Run** `go test ./... && go run ./cmd/contentcheck`. Expected: PASS; contentcheck shows 0 errors and still 21 warnings.
- [ ] **Step 5: Commit** "Add the level 2 and 6 replicable magic items".

### Task 2: The level 10 and 14 items

**Files:** `gen_items.py`, `content/example/items/magic.json`, `artificer_replicate_test.go`

**Interfaces:** consumes Task 1's `replicableEligible` and `TestReplicableItemNumbers`.

**Items.** Level 10 items are uncommon. Level 14 items are rare, except Arcane Propulsion Arm (very rare).

| Lvl | id | att. | Mechanics |
|---|---|---|---|
| 10 | boots_of_striding_and_springing | att. | `speed.walk` min 30, and a note "jump three times as far" |
| 10 | boots_of_the_winterlands | att. | `resist.cold` set 1, and a note (ignore difficult terrain from ice or snow; tolerate −50 °F) |
| 10 | bracers_of_archery | att. | `damage.ranged` note "+2 damage with longbows and shortbows; you're proficient with them" |
| 10 | brooch_of_shielding | att. | `resist.force` set 1, and a note "immune to magic missile" |
| 10 | eyes_of_the_eagle | att. | `skill.perception` note "advantage on Perception that relies on sight" |
| 10 | gauntlets_of_ogre_power | att. | `ability.str` min 19 |
| 10 | gloves_of_missile_snaring | att. | reaction "Snare Missile" (reduce by 1d10 + Dex; catch it at 0) |
| 10 | gloves_of_swimming_and_climbing | att. | `skill.athletics` note "+5 to climb or swim; climbing and swimming cost no extra movement" |
| 10 | hat_of_disguise | att. | spells `[disguise_self]`, no resource (at will) |
| 10 | headband_of_intellect | att. | `ability.int` min 19 |
| 10 | helm_of_telepathy | att. | spells `[detect_thoughts, suggestion]`, no resource; the text says Suggestion is once per dawn, DC 13 |
| 10 | medallion_of_thoughts | att. | spells `[detect_thoughts]`, resource 3 charges, dawn; DC 13 |
| 10 | necklace_of_adaptation | att. | `save.all` note "breathe in any environment; advantage on saves against harmful gases and vapours" |
| 10 | periapt_of_wound_closure | att. | `save.death` note "stabilise at the start of your turn when dying; hit dice heal double" |
| 10 | pipes_of_the_sewers | att. | action "Call Rats" |
| 10 | quiver_of_ehlonna | | text only (three compartments for arrows, javelins and longer items) |
| 10 | ring_of_jumping | att. | spells `[jump]`, no resource (at will, self only, in the text) |
| 10 | ring_of_mind_shielding | att. | `save.wis` note "immune to magic that reads your thoughts or detects lies; can hide your soul in the ring" |
| 10 | slippers_of_spider_climbing | att. | `speed.climb` note "climbing speed equal to your walking speed; walk on ceilings" |
| 10 | winged_boots | att. | action "Fly" (flying speed equal to your walking speed, 4 hours a day) |
| 14 | arcane_propulsion_arm | att. | action "Propel" (a weapon thrown from the arm gains range 20/60 and returns; its unarmed strike deals 1d8 force). Very rare. |
| 14 | belt_of_hill_giant_strength | att. | `ability.str` min 21 |
| 14 | boots_of_levitation | att. | spells `[levitate]`, no resource (at will, self only) |
| 14 | boots_of_speed | att. | bonus action "Boots of Speed" (double walking speed, opportunity attacks against you at disadvantage; 10 minutes a day) |
| 14 | bracers_of_defense | att. | `ac` add 2 with `requires: "no_armour_or_shield"` |
| 14 | cloak_of_the_bat | att. | `skill.stealth` advantage; action "Bat Form" (fly 40 in dim light or darkness, polymorph into a bat once per dawn) |
| 14 | dimensional_shackles | | action "Shackle" (stops teleportation and planar travel) |
| 14 | gem_of_seeing | att. | action "Truesight" (1 charge of 3: truesight 120 feet for 10 minutes) |
| 14 | horn_of_blasting | | action "Blast" (30-foot cone, Con DC 15, 5d6 thunder and Deafened, half on a success; 20% chance to explode) |
| 14 | ring_of_free_action | att. | `speed.walk` note "difficult terrain costs no extra movement; magic can't reduce your speed, paralyse or restrain you" |
| 14 | ring_of_the_ram | att. | action "Ram" (3 charges: +7 ranged spell attack, 2d10 force per charge, push 5 feet per charge) |

*Ruling:* Boots of the Winterlands' resistance and Bracers of Defense's AC are numbers. Their conditions (a temperature, no armour) are either always true or the existing `requires`.

- [ ] **Step 1: Extend the tests.**
  - `TestReplicableRoster`: eligible counts 37 at level 10 and 50 at level 14.
  - `TestReplicableItemNumbers` rows:
    - bracers of defense, attuned and unarmoured: AC +2
    - the same bracers in scale mail, or with a shield: no change from the bare sheet
    - the same bracers worn but unattuned: no change
    - headband of intellect on Int 16: Int 19
    - gauntlets of ogre power on Str 20 (a character built with Str 20): stays 20
    - belt of hill giant strength: Str 21
    - brooch of shielding: force resistance
  - `TestReplicableItemsBought`: a level 1 artificer (`artificerAt(1, "")`) who knows no infusions, wearing the attuned headband, with no infusion tags, gets Int 19 and no `infusion_*` warnings.
- [ ] **Step 2: Run** `go test -run 'TestReplicable' .`. Expected: FAIL (count 17 at level 10: the 16 from Task 1 plus Cloak of Protection).
- [ ] **Step 3: Add the level 10 and 14 rows** to `gen_items.py`, run it, and check `gen_infusions.py` still leaves `magic.json` unchanged.
- [ ] **Step 4: Run** `go test ./... && go run ./cmd/contentcheck`. Expected: PASS; contentcheck shows 0 errors and still 21 warnings.
- [ ] **Step 5: Commit** "Add the level 10 and 14 replicable magic items".
