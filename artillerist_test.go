package character

// artillerist_test.go - the Artillerist specialist of the legacy Artificer: its spells, the three
// Eldritch Cannons and how they grow at artificer level 9, Arcane Firearm and Fortified Position.

import (
	"slices"
	"strings"
	"testing"
)

// artilleristAt is artificerAt with the Artillerist specialist and one active cannon.
func artilleristAt(level int, cannon string) Character {
	c := artificerAt(level, "artillerist")
	c.Pets = []Pet{{ID: "c", CreatureID: cannon, SourceID: "artillerist_legacy_eldritch_cannon", Status: PetActive, CurrentHP: 5 * level}}
	return c
}

func hasNote(sh Sheet, prefix string) bool {
	return slices.ContainsFunc(sh.Notes, func(m Modifier) bool { return strings.HasPrefix(m.Note, prefix) })
}

func TestArtilleristBasics(t *testing.T) {
	lib := loadArtificerLib(t)
	sh := mustCompute(t, artilleristAt(3, "eldritch_cannon_force_ballista"), lib, Ruleset{})
	noContentWarnings(t, sh)
	if sh.Tools["woodcarvers_tools"].Level != ProfTrained {
		t.Errorf("woodcarver's tools %+v", sh.Tools["woodcarvers_tools"])
	}
	for _, id := range []string{"shield", "thunderwave"} {
		if !grantedSpell(t, sh, id) {
			t.Errorf("%s should be always prepared at level 3", id)
		}
	}
	if grantedSpell(t, sh, "fireball") {
		t.Error("fireball arrives at level 9")
	}
	if !grantedSpell(t, mustCompute(t, artilleristAt(9, "eldritch_cannon_force_ballista"), lib, Ruleset{}), "fireball") {
		t.Error("fireball at level 9")
	}
	if r, ok := findResource(sh, "artillerist_legacy_eldritch_cannon"); !ok || r.Max != 1 {
		t.Errorf("Eldritch Cannon resource = %+v (found %v), want 1", r, ok)
	}
	var src PetSourceView
	for _, s := range sh.PetSources {
		if s.SourceID == "artillerist_legacy_eldritch_cannon" {
			src = s
		}
	}
	if len(src.Creatures) != 3 {
		t.Errorf("cannon source = %+v, want three creatures", src)
	}
}

func TestEldritchCannonStats(t *testing.T) {
	lib := loadArtificerLib(t)
	sh := mustCompute(t, artilleristAt(3, "eldritch_cannon_force_ballista"), lib, Ruleset{})
	p := petOf(t, sh, "c")
	if p.AC != 18 || p.MaxHP != 15 {
		t.Errorf("AC %d, max HP %d; want 18 and 15", p.AC, p.MaxHP)
	}
	a, ok := petAttack(p, "Force Ballista")
	if want := artificerSource(t, sh).AttackBonus; !ok || a.ToHit != want || want != 5 || a.Damage != "2d8 force" {
		t.Errorf("Force Ballista = %+v (found %v), want +%d and 2d8 force", a, ok, want)
	}
	for _, d := range []DamageType{"poison", "psychic"} {
		if !slices.Contains(p.Immunities, d) {
			t.Errorf("immunities %v lack %s", p.Immunities, d)
		}
	}
}

func TestEldritchCannonScaling(t *testing.T) {
	lib := loadArtificerLib(t)
	p := petOf(t, mustCompute(t, artilleristAt(8, "eldritch_cannon_flamethrower"), lib, Ruleset{}), "c")
	if a, ok := petAttack(p, "Flamethrower"); !ok || a.Save != Dex || a.SaveDC != 14 || !strings.HasPrefix(a.Damage, "2d8") {
		t.Errorf("level 8 Flamethrower = %+v (found %v), want a DC 14 Dex save for 2d8", a, ok)
	}
	if _, ok := petAttack(p, "Detonate"); ok {
		t.Error("no Detonate before level 9")
	}
	p = petOf(t, mustCompute(t, artilleristAt(9, "eldritch_cannon_flamethrower"), lib, Ruleset{}), "c")
	if a, ok := petAttack(p, "Flamethrower"); !ok || !strings.HasPrefix(a.Damage, "3d8") {
		t.Errorf("level 9 Flamethrower = %+v (found %v), want 3d8", a, ok)
	}
	if a, ok := petAttack(p, "Detonate"); !ok || a.Save != Dex || a.SaveDC != 15 || a.Damage != "3d8 force" {
		t.Errorf("level 9 Detonate = %+v (found %v), want a DC 15 Dex save for 3d8 force", a, ok)
	}
	prot := petOf(t, mustCompute(t, artilleristAt(9, "eldritch_cannon_protector"), lib, Ruleset{}), "c")
	if !slices.ContainsFunc(prot.Actions, func(a Action) bool { return a.Name == "Protector" }) {
		t.Errorf("protector actions = %+v", prot.Actions)
	}
}

// The cannon reads the artificer level, not the character level.
func TestEldritchCannonMulticlass(t *testing.T) {
	lib := loadArtificerLib(t)
	c := artilleristAt(8, "eldritch_cannon_flamethrower")
	c.Classes = append(c.Classes, ClassLevel{ClassID: "wizard", Level: 4})
	p := petOf(t, mustCompute(t, c, lib, Ruleset{}), "c")
	if a, ok := petAttack(p, "Flamethrower"); !ok || !strings.HasPrefix(a.Damage, "2d8") {
		t.Errorf("Flamethrower = %+v (found %v), want 2d8", a, ok)
	}
	if p.MaxHP != 40 {
		t.Errorf("max HP %d, want 40", p.MaxHP)
	}
	if _, ok := petAttack(p, "Detonate"); ok {
		t.Error("no Detonate at artificer 8")
	}
}

func TestArtilleristLaterFeatures(t *testing.T) {
	lib := loadArtificerLib(t)
	if !hasNote(mustCompute(t, artilleristAt(5, "eldritch_cannon_protector"), lib, Ruleset{}), "Arcane Firearm") {
		t.Error("Arcane Firearm note at level 5")
	}
	if hasNote(mustCompute(t, artilleristAt(14, "eldritch_cannon_protector"), lib, Ruleset{}), "Fortified Position") {
		t.Error("no Fortified Position at level 14")
	}
	if !hasNote(mustCompute(t, artilleristAt(15, "eldritch_cannon_protector"), lib, Ruleset{}), "Fortified Position") {
		t.Error("Fortified Position notes at level 15")
	}
}

// Fortified Position allows two cannons at once from level 15; before that, a second one warns.
func TestFortifiedPositionTwoCannons(t *testing.T) {
	lib := loadArtificerLib(t)
	two := func(level int) Sheet {
		c := artilleristAt(level, "eldritch_cannon_flamethrower")
		c.Pets = append(c.Pets, Pet{ID: "d", CreatureID: "eldritch_cannon_protector", SourceID: "artillerist_legacy_eldritch_cannon", Status: PetActive, CurrentHP: 5 * level})
		return mustCompute(t, c, lib, Ruleset{})
	}
	if p := petOf(t, two(14), "c"); !hasPetWarning(p, WarnPetTooMany) {
		t.Errorf("two cannons at level 14 should warn: %+v", p.Warnings)
	}
	sh := two(15)
	for _, id := range []string{"c", "d"} {
		if p := petOf(t, sh, id); hasPetWarning(p, WarnPetTooMany) {
			t.Errorf("cannon %s at level 15: %+v", id, p.Warnings)
		}
	}
}

// Area attacks show their area, not a 5-foot reach.
func TestEldritchCannonAreas(t *testing.T) {
	lib := loadArtificerLib(t)
	p := petOf(t, mustCompute(t, artilleristAt(9, "eldritch_cannon_flamethrower"), lib, Ruleset{}), "c")
	for name, want := range map[string]string{"Flamethrower": "15-ft. cone", "Detonate": "20-ft. radius"} {
		if a, _ := petAttack(p, name); a.Range != want {
			t.Errorf("%s range %q, want %q", name, a.Range, want)
		}
	}
}
