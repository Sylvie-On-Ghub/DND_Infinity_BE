# Gunner Feat Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Add the Gunner feat, adapted to the 2024 feats, to the example content pack.

**Architecture:** Content only. The feat is a JSON feature modelled on `crossbow_expert`, with prerequisites, a Dex modifier, two `attack.ranged` notes and a `weapon_profs` grant.

**Tech Stack:** JSON content packs, Go tests.

**Spec:** `docs/superpowers/specs/2026-11-18-gunner-feat-design.md`

## Global Constraints

- The id is `gunner` and the name `Gunner`. Prerequisites: "Level 4+" (`level` min 4) and "Dexterity 13+" (`ability.dex` min 13).
- Every note starts with `Gunner:`.
- Weapon proficiencies: `musket`, `pistol`.

## Review Focus

1. A character who already has martial proficiency (a fighter) takes Gunner: no duplicate entries and no warnings (the test calls `noContentWarnings` on a fighter).
2. Dex 12 counts as 13 after the feat's own +1, so Dex 12 is ineligible when offered. Dex 11 warns `prereq_unmet` when taken anyway, as Crossbow Expert does (`TestGunnerEligibility`).

---

### Task 1: The `gunner` feat

**Files:**
- Modify: `content/example/features/feats.json` (insert after `crossbow_expert`)
- Test: `gunner_test.go` (new)

- [ ] **Step 1: Write the failing tests** in `gunner_test.go`, copying the style of `crossbow_expert_test.go`.
  - `TestGunnerEligibility`: offered on `fighter_asi_4`. Eligible at `fighterAt(4)`. At `fighterAt(3)` the reason is `"Level 4+"`. At Dex 12 the reason is `"Dexterity 13+"`. Taken at Dex 11, the sheet warns `WarnPrereqUnmet`.
  - `TestGunner`: a fighter at level 4 who took `gunner` has no content warnings, Dex 15 and exactly 2 notes starting with `Gunner:`.
  - `TestGunnerGrantsFirearms`: a wizard at level 4 who took `gunner` on `wizard_asi_4` has `pistol` and `musket` in `WeaponProfs`. The same wizard without the feat has neither.
- [ ] **Step 2: Run** `go test -run Gunner .`. Expected: FAIL (`gunner not offered`).
- [ ] **Step 3: Add the feat** to `feats.json` as the spec describes.
- [ ] **Step 4: Run** `go test ./... && go run ./cmd/contentcheck`. Expected: PASS, and contentcheck clean.
- [ ] **Step 5: Commit** "Add the Gunner feat".
