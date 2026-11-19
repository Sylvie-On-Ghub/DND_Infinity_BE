# Artificer (Legacy) design

## Why

Sylvie is planning a level-10 one-shot and wants the Tasha's Cauldron Artificer available, with the
Armorer and Artillerist specialists and the infusions. Nobody in particular is playing it yet, so
both specialists must work. Sylvie pasted the rules text for the class, both specialists and the
infusions; that paste is the rules source for this design.

## Goals

- Artificers of either specialist at every level, 1–20, come out with correct numbers: spell slots, prepared
  count, spell DC and attack, AC and weapon bonuses from infusions, resources, attunement limit,
  pets.
- Infusions are tied to real inventory items, scale at artificer level 10, and the infused-item
  limit is checked.
- Content is JSON wherever the engine already supports it. Go changes only where it doesn't
  (infusions and a few small gaps listed below).

## Non-goals

- Alchemist and Battle Smith.
- **Replicate Magic Item's items.** The infusion exists and can be learned more than once, but the
  replicable magic items that aren't in the content yet are a separate follow-up (see Later).
- Enforcing action economy, tool-in-hand requirements, or durations.

## Anti-goals

- An infusion bonus that applies without the item: +2 AC with no shield equipped.
- Silent double counting: an item carrying two infusions, or more infused items than allowed, with no
  warning.
- Changing how existing classes, items or `+1` tags behave.

## Approaches (infusions)

1. **Infusion tags on inventory items (chosen).** Known infusions are class picks. An inventory entry
   carries `infusion:<id>`, and the engine applies the infusion to that item: bonuses scaled by
   artificer level, item-kind checks, the infused-item limit, unknown-infusion warnings. Rules-text
   infusions add their text to the item. It's the most work, but the numbers are right and it
   extends the existing `+1` tag mechanism.
2. Infusions as switchable forms: quicker, but the bonus isn't tied to an item.
3. Text only, with players using `+1`/`+2` tags by hand: cheap, but the level-10 bump and the limit
   are left to memory.

Sylvie chose 1.

## Design

Everything lives in the `legacy-classes` pack, alongside the legacy paladin. Ids end in `_legacy` where
they would clash with 2024 content: the class is `artificer_legacy`, and features are prefixed
`artificer_legacy_`.

### 1. Base class

- **Class file** `classes/artificer_legacy.json`:
  - hit die 8
  - saves Con and Int
  - armour light, medium and shield; weapons simple
  - tools: thieves' tools and tinker's tools, plus one artisan's tool (choice)
  - skills: choose 2 from arcana, history, investigation, medicine, nature, perception, sleight of
    hand
  - multiclass: prerequisite Int 13; grants light, medium, shield, thieves' tools and tinker's tools
  - subclass level 3
  - starting equipment as a text feature, like `paladin_legacy_starting_equipment`
- **Spellcasting:**
  - ability Int, `divisor: 2`, `round_up: true`, start level 1, `prep: prepared`, ritual
  - prepared formula `mod.int + class_level.artificer_legacy / 2`, minimum 1
  - cantrips known: 2 at levels 1–9, 3 at 10–13, 4 at 14–20
  - The slot table must match the pasted table. Level 1 has 2 first-level slots, and the
    round-up divisor should produce that; a test pins it.
- **Spell list** `spell_lists/artificer_legacy.json`: the Tasha's artificer list.
  - Spells that already exist (2024 versions) are reused by id.
  - Missing spells up to 3rd level are added to `spells/artificer_legacy_spells.json` with short
    mechanical summaries in our own words. The official text is not copied. They are: booming
    blade, create bonfire, frostbite, lightning lure, magic stone, sword burst, absorb elements,
    catapult, snare, Tasha's caustic brew, arcane lock, pyrotechnics, rope trick, skywrite, catnap,
    flame arrows, intellect fortress, tiny servant.
  - Missing 4th–5th level spells are added the same way: elemental bane, fabricate, Leomund's
    secret chest, Mordenkainen's faithful hound, Mordenkainen's private sanctum, Otiluke's
    resilient sphere, summon construct, skill empowerment, transmute rock, and passwall (from the
    Armorer's spells). Some may already exist under a 2024 name; the builder checks before adding.
- **Features by level** (level: feature, and how it's modelled):
  - 1 **Magical Tinkering**: text and an action.
  - 1 **Spellcasting**: text. The tools-as-focus rule is text.
  - 1 **Firearm Proficiency (optional rule)**: text only. It's the DM's call, and players can add
    `musket`/`pistol` by hand.
  - 2 **Infuse Item**: see Infusions.
  - 3 **The Right Tool for the Job**: text.
  - 4, 8, 12, 16, 19 **Ability Score Improvement**: the same feat choice as other classes.
  - 6 **Tool Expertise**: tools the character is trained in become expert. If no grant or
    modifier does this yet, this is one of the small Go gaps.
  - 7 **Flash of Genius**: reaction action. Resource `artificer_legacy_flash_of_genius`, uses Int
    modifier (minimum 1), long rest.
  - 10 **Magic Item Adept**: `attunement.max` set to 4. Crafting is text.
  - 11 **Spell-Storing Item**:
    - a choice of one 1st- or 2nd-level artificer spell with a casting time of 1 action, re-picked
      when you store a new one
    - resource `artificer_legacy_spell_storing_item`, uses 2 × Int modifier (minimum 2), long rest
    - an action "Use Spell-Storing Item" naming the stored spell, using your spell DC and attack
  - 14 **Magic Item Savant**: attunement 5. Ignoring attunement requirements is text, because the
    engine doesn't check them.
  - 18 **Magic Item Master**: attunement 6.
  - 20 **Soul of Artifice**:
    - +1 to all saving throws per attuned item. This needs a new formula source counting attuned
      items, which is a small Go gap.
    - the reaction to drop to 1 HP instead of 0 is a reaction action with text.

### 2. Infusions

- **Learning infusions.** Each infusion is a feature tagged `artificer_infusion`, with
  `prerequisites` for its minimum artificer level (6, 10 or 14). Infuse Item (level 2) has a pick
  choice from that tag. The counts follow the Infusions Known column, 4/6/8/10/12, the way other
  growing pick counts work in the content. Replicate Magic Item may be picked more than once.
- **Infusion definition.** A feature with a new optional `infusion` block declares:
  - which items it can go on: item kinds and/or item tags and/or weapon properties. For example
    Enhanced Defense goes on `armour` or `shield`, Repeating Shot on a `weapon` with `ammunition`,
    Returning Weapon on a `weapon` with `thrown`, Enhanced Arcane Focus on items tagged
    `spellcasting_focus` that are a rod, staff or wand, Spell-Refueling Ring on items tagged `ring`.
  - whether the infused item requires attunement
  - the effect on the item:
    - a magic bonus that is `+1`, or `+1` rising to `+2` at artificer level 10 (Enhanced Defense,
      Enhanced Weapon, Enhanced Arcane Focus). It works like the existing `+X` tags: hit and damage
      on weapons, AC on armour and shields.
    - modifiers applied while the item is equipped (and attuned, if required). Examples: Enhanced
      Arcane Focus adds spell attack; Arcane Propulsion Armor adds +5 walking speed; Resistant
      Armor adds resistance; Repeating Shot and Radiant Weapon add +1 to hit and damage.
    - rules text added to the item's description, for everything the engine doesn't model.
- **Infusing an item.** An inventory entry's tags include `infusion:<id>`. For Resistant Armor it is
  `infusion:resistant_armor:<damage type>`, using one of the ten listed types. `resolveInvItem`
  applies the infusion as it applies `+X` today, so the rest of the engine sees a magic item.
- **Warnings** (permissive; nothing is rejected):
  - `infusion_unknown`: the character doesn't know that infusion.
  - `infusion_bad_item`: the item doesn't qualify.
  - `infusion_duplicate`: one infusion on two items, or an item with two infusions (outside Armor
    Modifications).
  - `infusion_over_limit`: more infused items than the Infused Items column allows (2/3/4/5/6 by
    level).
  - `infusion_bad_option`: a missing or invalid Resistant Armor damage type.
- **The roster** (from Sylvie's paste; all are in scope). Minimum level, then the items it can go
  on; "attune" means the infused item requires attunement:
  - Arcane Propulsion Armor: level 14, armour, attune. +5 walking speed; force gauntlets 1d8,
    thrown 20/60, as an attack; the rest is text.
  - Armor of Magical Strength: any level, armour, attune. 6 charges, used for Int to Str
    checks/saves or to avoid prone (text).
  - Armor of Tools (UA): any level, armour. Integrated tool, Int to checks (text).
  - Boots of the Winding Path: level 6, boots, attune. 15 ft teleport as a bonus action (text).
  - Enhanced Arcane Focus: any level, rod/staff/wand, attune. +1 (+2 at 10) spell attack; ignore
    half cover (note).
  - Enhanced Defense: any level, armour or shield. +1 (+2 at 10) AC.
  - Enhanced Weapon: any level, simple or martial weapon. +1 (+2 at 10) hit and damage.
  - Helm of Awareness: level 10, helmet, attune. Advantage on initiative, can't be surprised
    (notes).
  - Homunculus Servant: any level, a gem worth 100 gp or more (see below).
  - Mind Sharpener: any level, armour or robes. 4 charges to succeed on a concentration save (text).
  - Radiant Weapon: level 6, simple or martial weapon, attune. +1 hit and damage; light, and 4
    charges to blind (text).
  - Repeating Shot: any level, weapon with ammunition, attune. +1 hit and damage on ranged attacks;
    ignores Loading (text).
  - Replicate Magic Item: see below.
  - Repulsion Shield: level 6, shield, attune. +1 AC; 4 charges to push 15 ft (text).
  - Resistant Armor: level 6, armour, attune. Resistance to the chosen type.
  - Returning Weapon: any level, weapon with thrown. +1 hit and damage; it returns (text).
  - Spell-Refueling Ring: level 6, ring, attune. Recover a slot of 3rd level or lower, once a day
    (text and an action).
- **Already-magic items** *(my call)*. Infusions go on nonmagical objects. An infusion on an item
  that is already magic (a magic library item, or an entry with a `+X` tag) gets `infusion_bad_item`.
  Its effect still applies, keeping the engine permissive. Replicate Magic Item is the exception:
  its host is the magic item.
- **Replicate Magic Item** *(my call)*. It can be picked more than once. Each pick comes with a
  follow-up choice of one magic item. The options are library items tagged
  `replicable_artificer_2`, `_6`, `_10` or `_14`, gated by artificer level, and each item can be
  chosen only once. The entry for the replicated item (the library magic item itself) is tagged
  `infusion:replicate_magic_item`.
  - `infusion_bad_item`: the item isn't one of the character's chosen replicable items.
  - `infusion_duplicate`: the same replicated item is infused twice. Using Replicate on several
    different chosen items is fine.
  - Step 2 tags the replicable items that already exist (for example Bag of Holding, Cloak of
    Protection, Amulet of Health). Later adds the rest.
- **Homunculus Servant.** Knowing it grants a pet: a creature `homunculus_servant_legacy` built like
  the primal companions (owner pb, owner spell attack, HP 1 + owner Int mod + owner artificer
  level, the Force Strike attack). The gem it's infused into is tagged like any other infused item,
  so it counts toward the limit.
- **Plain items** some infusions need, added to `example/items` if missing: `boots`, `helmet`, a
  plain `ring` tagged `ring`, and a gem worth 100 gp. Robes already exist. *(My call: the only
  rings in the content are magic.)*

### 3. Armorer (subclass `armorer`)

- **Level 3:**
  - Tools of the Trade: heavy armour and smith's tools. If smith's tools are already known, the
    character gets a choice of another artisan's tool. Builder: if the engine can't tell, use a text
    note.
  - Armorer Spells: always prepared, by level, as `granted_spells`: magic missile and thunderwave
    (3), mirror image and shatter (5), hypnotic pattern and lightning bolt (9), fire shield and
    greater invisibility (13), passwall and wall of force (17).
  - Arcane Armor: action plus text. The Strength requirement isn't modelled by the engine, so
    nothing changes there.
- **Armor Model:** a pick choice at level 3, Guardian or Infiltrator. It changes when the player
  edits the selection, which matches "change on a short or long rest". It's not a form, because
  forms end on a long rest.
  - Guardian:
    - Thunder Gauntlets: an action attack, simple melee, 1d8 thunder, ability Int, proficient, with
      the distraction rider as text.
    - Defensive Field: a bonus action. Resource of PB uses per long rest. Temp HP equal to
      artificer level, as text with the number.
  - Infiltrator:
    - Lightning Launcher: an action attack, ranged 90/300, 1d6 lightning, ability Int, proficient,
      with "+1d6 once per turn" as a note.
    - Powered Steps: +5 walking speed.
    - Dampening Field: Stealth advantage as a note.
- **Level 5, Extra Attack:** the same feature shape the other classes use.
- **Level 9, Armor Modifications:**
  - The equipped armour entry may carry up to 4 infusion tags, one each for chest, boots, helmet and
    the model's weapon.
  - The limit rises by 2, but only for infusions on that armour entry.
  - A weapon infusion on the armour (Enhanced Weapon, Radiant Weapon) applies its bonus to the
    model's weapon attack.
- **Level 15, Perfected Armor:**
  - Guardian: a reaction action that pulls a creature 25 ft. Strength save against your spell DC;
    then a melee attack if it ends within 5 ft. Resource of PB uses per long rest.
  - Infiltrator: notes on Lightning Launcher. Struck targets glimmer: disadvantage on attacks
    against you, and the next attack against them has advantage and +1d6 lightning on a hit.

### 4. Artillerist (subclass `artillerist`)

- **Level 3:**
  - Tool Proficiency: woodcarver's tools, with the same "already proficient" handling as the
    Armorer.
  - Artillerist Spells: shield and thunderwave (3), scorching ray and shatter (5), fireball and
    wind wall (9), ice storm and wall of fire (13), cone of cold and wall of force (17).
  - Eldritch Cannon: an action, plus a resource of 1 per long rest (or spend a spell slot, as text).
    It grants pets: three creatures tagged `eldritch_cannon`.
    - The three are Flamethrower, Force Ballista and Protector.
    - Each has AC 18, HP 5 × owner artificer level, poison and psychic immunity, all scores 10, and
      walk/climb 15.
    - Activation is the cannon's bonus-action attack or effect, using the owner's spell attack or
      spell DC: 2d8 fire in a cone (Dex save), 2d8 force (attack, push 5 ft), or 1d8 + Int temp HP.
- **Level 5, Arcane Firearm:** a note on spell damage: "+1d8 to one damage roll of an artificer spell
  cast through your arcane firearm".
- **Level 9, Explosive Cannon:** cannon damage rises by 1d8, and Detonate (3d8 force, Dex save,
  20 ft) becomes an action. A creature attack's dice can't change with the owner's level yet, so
  this is a small Go gap. The builder adds the smallest way for a creature attack's dice to depend
  on an owner class level, and the same for a save DC in the description.
- **Level 15, Fortified Position:**
  - Half cover (+2 AC and Dex saves) within 10 ft of a cannon, as a note.
  - Two cannons at once. Pets have no count limit, so this needs nothing new. The Eldritch Cannon
    resource doesn't change, because both cannons come from one action.

## Order of work

Each step is finished and tested before the next:

1. Base class and spells
2. Infusions
3. Armorer
4. Artillerist
5. Later: replicable magic items that are missing from the content

## Left to the builder

- Exact JSON shapes and Go names for the `infusion` block, the creature dice-by-level field and the
  attuned-items formula source.
  They should follow existing patterns (`+X` tags, tiers, formulas).
- How Tool Expertise upgrades tools, if no existing grant does it.
- Wording of the rules-text summaries.
