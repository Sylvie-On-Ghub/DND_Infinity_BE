# Gunner feat

**Why:** Sylvie wants the Gunner feat (Tasha's Cauldron of Everything) available for characters
picking a feat. The example pack already has the Musket and Pistol.

**Approaches:**
1. Tasha's as written: no prerequisites, any feat slot.
2. **Adapted to the 2024 feats (chosen):** the same benefits as a General feat with Level 4+ and
   Dexterity 13+ prerequisites, like Crossbow Expert, so it behaves like the other feats.

**Design:** a new feat `gunner` in `content/example/features/feats.json`, next to `crossbow_expert`,
modelled on it:
- `origin: feat`, with a 2024-style description: "General feat (Level 4+, Dexterity 13+). Ability
  Score Increase: increase your Dexterity score by 1, to a maximum of 20. Firearms Proficiency: …
  Quick Fingers: you ignore the Loading property of firearms. Close Quarters Shooter: being within 5
  feet of an enemy doesn't impose Disadvantage on your ranged attack rolls."
- Prerequisites `level` min 4 ("Level 4+") and `ability.dex` min 13 ("Dexterity 13+").
- Modifiers: `ability.dex` add 1; two `attack.ranged` notes, one for ignoring Loading on firearms and
  one for no Disadvantage within 5 feet on ranged attacks (all ranged attacks, as in Tasha's).
- Grants: `weapon_profs` `musket` and `pistol`. These are the pack's firearms. A firearm added later
  needs adding here too.

**Tests:** `gunner_test.go` in the style of `crossbow_expert_test.go`. They check that the feat is
offered and eligible at level 4 with Dex 14, ineligible at level 3 and at Dex 12, and that taking it
gives +1 Dex, the two notes and proficiency with the Pistol.

**Non-goals:** the engine still doesn't model Loading or close-range Disadvantage. The notes remind
the player, as Crossbow Expert's do.
