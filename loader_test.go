package character

// loader_test.go - tests for content loading and validation.
// Most use in-memory packs (testing/fstest), so they need no files on disk.
// The example-pack tests read content/example and content/classes and skip themselves if those folders
// aren't there.
// Written without being able to run them: a failure may be a test mistake as much as a code bug.

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"testing/fstest"
)

// ---------------------------------------------------------------------------
// Helpers
// ---------------------------------------------------------------------------

func memPack(name string, files map[string]string) PackSource {
	m := fstest.MapFS{}
	for p, c := range files {
		m[p] = &fstest.MapFile{Data: []byte(c)}
	}
	return PackSource{Name: name, FS: m}
}

func mustLoad(t *testing.T, opts LoadOptions, packs ...PackSource) *ContentLibrary {
	t.Helper()
	lib, err := LoadPacks(opts, packs...)
	if err != nil {
		t.Fatalf("LoadPacks: %v", err)
	}
	return lib
}

func hasIssue(lib *ContentLibrary, sev Severity, substr string) bool {
	for _, is := range lib.Issues() {
		if is.Severity == sev && strings.Contains(is.Message, substr) {
			return true
		}
	}
	return false
}

func dumpIssues(t *testing.T, lib *ContentLibrary) {
	t.Helper()
	for _, is := range lib.Issues() {
		t.Log(is)
	}
}

// ---------------------------------------------------------------------------
// Parsing
// ---------------------------------------------------------------------------

func TestLoaderAcceptsObjectsAndArrays(t *testing.T) {
	lib := mustLoad(t, LoadOptions{}, memPack("p", map[string]string{
		"features/one.json":  `{"id":"one","name":"One","origin":"feat"}`,
		"features/many.json": `[{"id":"two","name":"Two","origin":"feat"},{"id":"three","name":"Three","origin":"feat"}]`,
	}))
	for _, id := range []string{"one", "two", "three"} {
		if _, err := lib.Feature(id); err != nil {
			t.Errorf("feature %q not loaded: %v", id, err)
		}
	}
	if lib.HasErrors() {
		dumpIssues(t, lib)
		t.Error("unexpected errors")
	}
}

func TestLoaderRejectsUnknownFields(t *testing.T) {
	lib := mustLoad(t, LoadOptions{}, memPack("p", map[string]string{
		"features/bad.json": `{"id":"x","name":"X","origin":"feat","descripton":"typo"}`,
	}))
	found := false
	for _, is := range lib.Issues() {
		if is.Severity == SevError && strings.Contains(is.Message, "descripton") {
			found = true
			if is.File != "features/bad.json" {
				t.Errorf("issue file = %q, want features/bad.json", is.File)
			}
		}
	}
	if !found {
		t.Errorf("expected an error naming the unknown field, got %v", lib.Issues())
	}
	if _, err := lib.Feature("x"); err == nil {
		t.Error("a file with an unknown field should be skipped, not half-loaded")
	}
}

func TestLoaderReportsLineNumbers(t *testing.T) {
	lib := mustLoad(t, LoadOptions{}, memPack("p", map[string]string{
		"features/broken.json": "{\n  \"id\": \"x\",\n  \"name\": \n}",
	}))
	if !hasIssue(lib, SevError, "near line 3") && !hasIssue(lib, SevError, "near line 4") {
		t.Errorf("expected a syntax error with a line number near the end, got %v", lib.Issues())
	}
}

func TestLoaderEmptyAndTrailingContent(t *testing.T) {
	lib := mustLoad(t, LoadOptions{}, memPack("p", map[string]string{
		"features/empty.json":    "   \n",
		"features/trailing.json": `{"id":"t","name":"T","origin":"feat"} {"id":"u"}`,
	}))
	if !hasIssue(lib, SevError, "empty") {
		t.Error("expected an error for the empty file")
	}
	if !hasIssue(lib, SevError, "unexpected content") {
		t.Error("expected an error for content after the first value")
	}
}

func TestLoaderIgnoresUnknownFolders(t *testing.T) {
	lib := mustLoad(t, LoadOptions{}, memPack("p", map[string]string{
		"notes/readme.json": `{}`,
	}))
	if !hasIssue(lib, SevWarning, "ignored") {
		t.Errorf("expected an ignored-file warning, got %v", lib.Issues())
	}
}

func TestLibraryNotFoundErrors(t *testing.T) {
	lib := mustLoad(t, LoadOptions{}, memPack("p", map[string]string{}))
	if _, err := lib.Feature("nope"); err == nil {
		t.Error("expected an error for a missing feature")
	}
	if _, err := lib.Class("nope"); err == nil {
		t.Error("expected an error for a missing class")
	}
	if _, err := lib.Spell("nope"); err == nil {
		t.Error("expected an error for a missing spell")
	}
}

// ---------------------------------------------------------------------------
// Layering
// ---------------------------------------------------------------------------

func TestLoaderDuplicateIDInOnePack(t *testing.T) {
	lib := mustLoad(t, LoadOptions{}, memPack("p", map[string]string{
		"features/a.json": `{"id":"dup","name":"A","origin":"feat"}`,
		"features/b.json": `{"id":"dup","name":"B","origin":"feat"}`,
	}))
	if !hasIssue(lib, SevError, "duplicate id") {
		t.Errorf("expected a duplicate id error, got %v", lib.Issues())
	}
	if f, _ := lib.Feature("dup"); f.Name != "A" {
		t.Errorf("first definition should win inside a pack, got %q", f.Name)
	}
}

func TestLoaderLaterPackOverrides(t *testing.T) {
	base := memPack("base", map[string]string{"features/f.json": `{"id":"f","name":"Base","origin":"feat"}`})
	home := memPack("home", map[string]string{"features/f.json": `{"id":"f","name":"Override","origin":"feat"}`})
	lib := mustLoad(t, LoadOptions{}, base, home)

	if f, _ := lib.Feature("f"); f.Name != "Override" {
		t.Errorf("feature name = %q, want Override", f.Name)
	}
	if !hasIssue(lib, SevWarning, "overrides") {
		t.Errorf("expected an override warning, got %v", lib.Issues())
	}
	if lib.HasErrors() {
		t.Error("an override is a warning, not an error")
	}
}

func TestLoaderPackJSONSetsName(t *testing.T) {
	lib := mustLoad(t, LoadOptions{}, memPack("folder_name", map[string]string{
		"pack.json":         `{"id":"nice_name","name":"Nice","version":"1"}`,
		"features/bad.json": `{"id":"x","bogus":1}`,
	}))
	for _, is := range lib.Issues() {
		if is.Pack != "nice_name" {
			t.Errorf("issue pack = %q, want nice_name", is.Pack)
		}
	}
}

func TestSkillOverrideKeepsPosition(t *testing.T) {
	one := memPack("one", map[string]string{"skills.json": `[
		{"id":"a","name":"A","default_ability":"str"},
		{"id":"b","name":"B","default_ability":"dex"}]`})
	two := memPack("two", map[string]string{"skills.json": `[{"id":"b","name":"B2","default_ability":"wis"}]`})
	lib := mustLoad(t, LoadOptions{}, one, two)

	sk := lib.Skills()
	if len(sk) != 2 || sk[0].ID != "a" || sk[1].ID != "b" || sk[1].Name != "B2" || sk[1].DefaultAbility != Wis {
		t.Errorf("skills = %+v, want a then an overridden b", sk)
	}
}

// ---------------------------------------------------------------------------
// Validation
// ---------------------------------------------------------------------------

func TestValidationDanglingClassFeature(t *testing.T) {
	lib := mustLoad(t, LoadOptions{}, memPack("p", map[string]string{
		"classes/c.json": `{"id":"c","name":"C","hit_die":8,"levels":[["missing_feature"]]}`,
	}))
	if !hasIssue(lib, SevError, "unknown feature") {
		t.Errorf("expected an unknown feature error, got %v", lib.Issues())
	}
}

func TestValidationBadModifiers(t *testing.T) {
	lib := mustLoad(t, LoadOptions{}, memPack("p", map[string]string{
		"features/f.json": `{"id":"f","name":"F","origin":"feat","modifiers":[
			{"target":"skil.stealth","kind":"add","value":1},
			{"target":"ac","kind":"plus","value":1},
			{"target":"damage.melee","kind":"add","dice":"d6"}]}`,
	}))
	for _, want := range []string{"unknown target", "unknown kind", "must look like"} {
		if !hasIssue(lib, SevError, want) {
			t.Errorf("expected an error containing %q, got %v", want, lib.Issues())
		}
	}
}

func TestValidationChoiceProblems(t *testing.T) {
	lib := mustLoad(t, LoadOptions{}, memPack("p", map[string]string{
		"features/f.json": `{"id":"f","name":"F","origin":"feat","choices":[
			{"id":"c","prompt":"p","kind":"pick","count":0,
			 "options":[{"id":"a","name":"A"}],"filter":{"type":"skill"}}]}`,
	}))
	for _, want := range []string{"count of at least 1", "exactly one of"} {
		if !hasIssue(lib, SevError, want) {
			t.Errorf("expected an error containing %q, got %v", want, lib.Issues())
		}
	}
}

func TestValidationForms(t *testing.T) {
	lib := mustLoad(t, LoadOptions{}, memPack("p", map[string]string{
		"features/a.json": `{"id":"a","name":"A","origin":"feat","form":{"id":"rage","name":"Rage"},
			"modifiers":[{"target":"ac","kind":"add","value":1,"form":"nope"}],
			"form_choices":[
				{"form":"rage","id":"c","prompt":"p","kind":"allocate","points":2,"options":[{"id":"x","name":"X"}]},
				{"form":"nope","id":"d","prompt":"p","kind":"pick","count":1,"options":[{"id":"x","name":"X"}]}]}`,
		"features/b.json": `{"id":"b","name":"B","origin":"feat","form":{"id":"rage","name":"Rage Again"}}`,
		"features/c.json": `{"id":"c","name":"C","origin":"feat","form":{"id":"","name":""}}`,
	}))
	for _, want := range []string{`form "rage"`, `unknown form "nope"`, "form choice", "form needs an id and a name"} {
		if !hasIssue(lib, SevError, want) {
			t.Errorf("expected an error containing %q, got %v", want, lib.Issues())
		}
	}
}

func TestValidationFormChoiceShape(t *testing.T) {
	lib := mustLoad(t, LoadOptions{}, memPack("p", map[string]string{
		"features/a.json": `{"id":"a","name":"A","origin":"feat","form":{"id":"rage","name":"Rage"},
			"form_choices":[
				{"form":"rage","id":"f","prompt":"p","kind":"pick","count":1,"filter":{"type":"skill"}},
				{"form":"rage","id":"m","prompt":"p","kind":"pick","count":1,
				 "options":[{"id":"x","name":"X","modifiers":[{"target":"skil.stealth","kind":"add","value":1}]}]}]}`,
	}))
	for _, want := range []string{"need explicit options", "unknown target"} {
		if !hasIssue(lib, SevError, want) {
			t.Errorf("expected an error containing %q, got %v", want, lib.Issues())
		}
	}
}

func TestValidationFormChoiceGrantsAndCollisions(t *testing.T) {
	lib := mustLoad(t, LoadOptions{}, memPack("p", map[string]string{
		"features/a.json": `{"id":"a","name":"A","origin":"feat","form":{"id":"rage","name":"Rage","no_cost":true},
			"form_choices":[{"form":"rage","id":"animal","prompt":"p","kind":"pick","count":1,
			 "options":[{"id":"x","name":"X","grants":{"languages":["elvish"]}}]}]}`,
		"features/b.json": `{"id":"b","name":"B","origin":"feat",
			"form_choices":[{"form":"rage","id":"animal","prompt":"p","kind":"pick","count":1,
			 "options":[{"id":"y","name":"Y"}]}]}`,
	}))
	for _, want := range []string{"would be ignored", "already has a choice with this id"} {
		if !hasIssue(lib, SevError, want) {
			t.Errorf("expected an error containing %q, got %v", want, lib.Issues())
		}
	}
}

func TestValidationFormNoResource(t *testing.T) {
	lib := mustLoad(t, LoadOptions{}, memPack("p", map[string]string{
		"features/costly.json": `{"id":"costly","name":"Costly","origin":"feat","form":{"id":"a","name":"A"}}`,
		"features/free.json":   `{"id":"free","name":"Free","origin":"feat","form":{"id":"b","name":"B","no_cost":true}}`,
		"features/tiered.json": `{"id":"tiered","name":"Tiered","origin":"feat","form":{"id":"c","name":"C"},
			"tiers":[{"min_level":1,"resource":{"name":"R","max":1,"recharge":"long_rest"}}]}`,
	}))
	if !hasIssue(lib, SevWarning, "form a has no resource") {
		t.Errorf("expected a no-resource warning for form a, got %v", lib.Issues())
	}
	for _, is := range lib.Issues() {
		if is.Severity == SevWarning && (strings.Contains(is.Message, "form b") || strings.Contains(is.Message, "form c")) {
			t.Errorf("unexpected warning: %v", is)
		}
	}
}

func TestValidationFormOK(t *testing.T) {
	lib := mustLoad(t, LoadOptions{}, memPack("p", map[string]string{
		"features/a.json": `{"id":"a","name":"A","origin":"feat","form":{"id":"rage","name":"Rage","no_cost":true},
			"modifiers":[{"target":"resist.fire","kind":"add","value":1,"form":"rage"}]}`,
		"features/b.json": `{"id":"b","name":"B","origin":"feat",
			"form_choices":[{"form":"rage","id":"animal","prompt":"p","kind":"pick","count":1,
			 "options":[{"id":"bear","name":"Bear","modifiers":[{"target":"resist.cold","kind":"add","value":1}]}]}]}`,
	}))
	if len(lib.Issues()) != 0 {
		t.Errorf("expected no issues, got %v", lib.Issues())
	}
}

func TestValidationNewRequires(t *testing.T) {
	lib := mustLoad(t, LoadOptions{}, memPack("p", map[string]string{
		"classes/sorcerer.json": `{"id":"sorcerer","name":"Sorcerer","hit_die":6,"levels":[]}`,
		"features/ok.json": `{"id":"ok","name":"Ok","origin":"feat","modifiers":[
			{"target":"damage.all","kind":"add","value":2,"requires":"strength_attack"},
			{"target":"ac","kind":"add","value":1,"requires":"only_caster:sorcerer"}]}`,
		"features/bad.json": `{"id":"bad","name":"Bad","origin":"feat","modifiers":[
			{"target":"ac","kind":"add","value":1,"requires":"strength_attack"},
			{"target":"ac","kind":"add","value":1,"requires":"only_caster:"},
			{"target":"ac","kind":"add","value":1,"requires":"only_caster:nope"}]}`,
	}))
	for _, want := range []string{"only works on attack or damage targets", "needs a class id", `unknown class "nope"`} {
		if !hasIssue(lib, SevError, want) {
			t.Errorf("expected an error containing %q, got %v", want, lib.Issues())
		}
	}
	for _, is := range lib.Issues() {
		if is.Kind == "feature" && is.ID == "ok" {
			t.Errorf("feature ok should load cleanly, got %v", is)
		}
	}
}

func TestValidationSkillReferences(t *testing.T) {
	feature := `{"id":"f","name":"F","origin":"feat",
		"grants":{"skills":{"stealth":"trained"}},
		"modifiers":[{"target":"skill.stealth","kind":"add","value":1}]}`

	without := mustLoad(t, LoadOptions{}, memPack("p", map[string]string{"features/f.json": feature}))
	if !hasIssue(without, SevError, "unknown skill") || !hasIssue(without, SevError, "unknown target") {
		t.Errorf("expected unknown skill and target errors without a skills file, got %v", without.Issues())
	}

	with := mustLoad(t, LoadOptions{}, memPack("p", map[string]string{
		"skills.json":     `[{"id":"stealth","name":"Stealth","default_ability":"dex"}]`,
		"features/f.json": feature,
	}))
	if with.HasErrors() {
		dumpIssues(t, with)
		t.Error("a defined skill should satisfy both references")
	}
}

func TestValidationSpellContent(t *testing.T) {
	lib := mustLoad(t, LoadOptions{}, memPack("p", map[string]string{
		"spells/s.json": `{"id":"s","name":"S","level":12,"save":"luck","effects":[
			{"kind":"burn","dice":"3d4+3"}]}`,
		"spell_lists/l.json": `{"id":"l","name":"L","spell_ids":["ghost"]}`,
	}))
	for _, want := range []string{"between 0", "is not an ability", "must be damage or healing", "must look like", "unknown spell"} {
		if !hasIssue(lib, SevError, want) {
			t.Errorf("expected an error containing %q, got %v", want, lib.Issues())
		}
	}
}

func TestValidationClassSpellcasting(t *testing.T) {
	lib := mustLoad(t, LoadOptions{}, memPack("p", map[string]string{
		"classes/c.json": `{"id":"c","name":"C","hit_die":6,"levels":[],
			"spellcasting":{"ability":"int","divisor":1,"prep":"sometimes","spell_list_id":"nothing"}}`,
	}))
	for _, want := range []string{"prep", "unknown spell list"} {
		if !hasIssue(lib, SevError, want) {
			t.Errorf("expected an error containing %q, got %v", want, lib.Issues())
		}
	}
}

func TestStrictModeReturnsAnError(t *testing.T) {
	bad := memPack("p", map[string]string{
		"features/f.json": `{"id":"f","name":"F","origin":"feat","modifiers":[{"target":"ac","kind":"plus"}]}`,
	})

	lib, err := LoadPacks(LoadOptions{Strict: true}, bad)
	if err == nil {
		t.Error("strict mode should return an error for content errors")
	}
	if lib == nil || !lib.HasErrors() {
		t.Error("strict mode should still hand back the library so issues can be printed")
	}

	lib, err = LoadPacks(LoadOptions{}, bad)
	if err != nil || !lib.HasErrors() {
		t.Errorf("permissive mode should load and report: err=%v, hasErrors=%v", err, lib != nil && lib.HasErrors())
	}
}

// ---------------------------------------------------------------------------
// The example pack, end to end
// ---------------------------------------------------------------------------

func loadExample(t *testing.T) *ContentLibrary {
	t.Helper()
	if _, err := os.Stat("content/example"); err != nil {
		t.Skip("content/example not found: copy the content folder next to the Go files to run this test")
	}
	if _, err := os.Stat("content/classes"); err != nil {
		t.Skip("content/classes not found: copy the content folder next to the Go files to run this test")
	}
	lib, err := LoadDirs(LoadOptions{Strict: true}, "content/example", "content/classes")
	if err != nil {
		if lib != nil {
			dumpIssues(t, lib)
		}
		t.Fatalf("the example and classes packs failed to load: %v", err)
	}
	return lib
}

// noContentWarnings fails on sheet warnings that would mean the content and the engine disagree.
func noContentWarnings(t *testing.T, sh Sheet) {
	t.Helper()
	for _, w := range sh.Warnings {
		switch w.Code {
		case WarnUnknownID, WarnUnknownTarget, WarnNotInPool, WarnBadDice,
			WarnUnknownTerm, WarnSpellTooHigh, WarnMissingLevelData:
			t.Errorf("unexpected warning %s: %s", w.Code, w.Message)
		}
	}
}

func TestLoaderChecksSubclassSpellcasting(t *testing.T) {
	lib, _ := LoadPacks(LoadOptions{}, memPack("p", map[string]string{
		"classes/c.json": `{"id":"c","name":"C","hit_die":8,"levels":[],"subclass_level":3,
			"spellcasting":{"ability":"int","divisor":1,"prep":"prepared"},
			"subclasses":[
				{"id":"both","name":"Both","levels":[],"spellcasting":{"ability":"int","divisor":3,"prep":"prepared"}},
				{"id":"bad","name":"Bad","levels":[],"spellcasting":{"ability":"luck","divisor":3,"prep":"prepared","spell_list_id":"nope"}}]}`,
	}))
	for _, want := range []string{
		`subclass "both" has spellcasting, but so does the class`,
		`subclass "bad" spellcasting: ability "luck" is not an ability`,
		`subclass "bad" spellcasting: unknown spell list "nope"`,
	} {
		if !hasIssue(lib, SevError, want) {
			t.Errorf("missing error %q", want)
			dumpIssues(t, lib)
		}
	}
}

func TestExamplePackLoadsClean(t *testing.T) {
	lib := loadExample(t)
	c := lib.Counts()
	if c["skills"] != 18 || c["classes"] != 11 || c["spell_lists"] != 7 {
		t.Errorf("counts = %v", c)
	}
	for _, is := range lib.Issues() {
		t.Log(is) // warnings are fine; they are shown with -v
	}
}

func TestExampleRogueEndToEnd(t *testing.T) {
	lib := loadExample(t)
	c := Character{
		ID: "r1", Name: "Test Rogue",
		Abilities: map[Ability]AbilityScore{
			Str: {Score: 10}, Dex: {Score: 16}, Con: {Score: 14}, Int: {Score: 12}, Wis: {Score: 10}, Cha: {Score: 10},
		},
		Classes: []ClassLevel{{ClassID: "rogue", SubclassID: "thief", Level: 5, RolledHP: []int{8, 5, 5, 5, 5}}},
		Selections: []Selection{
			{FeatureID: "class:rogue:start", ChoiceID: "skills", Picked: []string{"stealth", "perception", "acrobatics", "sleight_of_hand"}},
			{FeatureID: "rogue_expertise_1", ChoiceID: "expertise", Picked: []string{"stealth", "sleight_of_hand"}},
		},
		Inventory: []InventoryItem{
			{ItemID: "leather_armor", Quantity: 1, Equipped: true},
			{ItemID: "dagger", Quantity: 1, Equipped: true},
		},
	}
	sh := mustCompute(t, c, lib, Ruleset{})
	noContentWarnings(t, sh)

	if sh.ProficiencyBonus != 3 {
		t.Errorf("PB = %d, want 3", sh.ProficiencyBonus)
	}
	if got := sh.Abilities[Dex].SaveBonus; got != 6 { // +3 mod, +3 PB
		t.Errorf("dex save = %d, want 6", got)
	}
	if got := sh.Abilities[Int].SaveBonus; got != 4 { // +1 mod, +3 PB
		t.Errorf("int save = %d, want 4", got)
	}
	if got := sh.Abilities[Wis].SaveProf; got {
		t.Error("wis save should not be proficient")
	}
	if got := sh.Skills["stealth"].Bonus; got != 9 { // +3 mod, expertise 2 x 3
		t.Errorf("stealth = %d, want 9", got)
	}
	if got := sh.Skills["perception"].Passive; got != 13 { // 10 + 0 + 3
		t.Errorf("passive perception = %d, want 13", got)
	}
	if sh.AC != 14 || sh.ACDetail.FormulaID != "leather_armor" { // 11 + Dex 3
		t.Errorf("AC = %d via %q, want 14 via leather_armor", sh.AC, sh.ACDetail.FormulaID)
	}
	if sh.MaxHP != 38 { // 28 rolled + 5 levels x Con +2
		t.Errorf("max HP = %d, want 38", sh.MaxHP)
	}

	a, ok := findAttack(sh, "Dagger")
	if !ok {
		t.Fatalf("no dagger attack in %+v", sh.Attacks)
	}
	if a.Ability != Dex || a.ToHit != 6 || a.DamageBonus != 3 {
		t.Errorf("dagger = %s, to hit %d, damage %d; want dex, 6, 3", a.Ability, a.ToHit, a.DamageBonus)
	}
	if len(a.DamageRiders) != 1 || a.DamageRiders[0].Dice != "3d6" {
		t.Errorf("sneak attack riders = %+v, want one 3d6 at level 5", a.DamageRiders)
	}

	if _, ok := findPending(sh, "rogue_asi_4", "feat"); !ok {
		t.Error("the level 4 feat (or ability score improvement) should be pending")
	}
	if _, ok := findPending(sh, "class:rogue:start", "skills"); ok {
		t.Error("starting skills were all chosen")
	}
	if _, ok := findPending(sh, "class:rogue", "subclass"); ok {
		t.Error("the subclass was chosen")
	}
}

func TestExampleWizardEndToEnd(t *testing.T) {
	lib := loadExample(t)
	c := Character{
		ID: "w1", Name: "Test Wizard",
		Abilities: map[Ability]AbilityScore{Int: {Score: 16}},
		Classes:   []ClassLevel{{ClassID: "wizard", Level: 5, RolledHP: []int{6, 4, 4, 4, 4}}},
		Selections: []Selection{
			{FeatureID: "class:wizard:start", ChoiceID: "skills", Picked: []string{"arcana", "history"}},
		},
		Spellbooks: map[string]SpellState{"class:wizard": {
			Cantrips: []string{"fire_bolt", "mage_hand"},
			Book:     []string{"fireball", "magic_missile", "shield"},
			Prepared: []string{"fireball", "magic_missile", "shield"},
		}},
	}
	sh := mustCompute(t, c, lib, Ruleset{})
	noContentWarnings(t, sh)

	got := slotMaxes(sh)
	if got[1] != 4 || got[2] != 3 || got[3] != 2 || len(got) != 3 {
		t.Errorf("slots = %v, want 4/3/2", got)
	}

	src, ok := findSource(sh, "class:wizard")
	if !ok {
		t.Fatalf("no wizard source in %+v", sh.Spellcasting)
	}
	if src.SaveDC != 14 || src.CantripsAllowed != 4 || src.SpellsAllowed != 9 { // 8+3+3; table; table
		t.Errorf("DC %d, cantrips allowed %d, spells allowed %d; want 14, 4, 9", src.SaveDC, src.CantripsAllowed, src.SpellsAllowed)
	}
	bolt, ok := findSpell(src.Cantrips, "fire_bolt")
	if !ok || len(bolt.Effects) != 1 || bolt.Effects[0].Dice != "2d10" {
		t.Errorf("fire bolt at level 5 = %+v, want 2d10", bolt)
	}
	ball, ok := findSpell(src.Spells, "fireball")
	if !ok || ball.SaveDC != 14 || len(ball.Effects) != 1 || ball.Effects[0].Dice != "8d6" {
		t.Errorf("fireball = %+v, want DC 14 and 8d6", ball)
	}

	if p, ok := findPending(sh, "spells:class:wizard", "cantrips"); !ok || p.Remaining != 2 {
		t.Errorf("expected 2 cantrips pending, got %+v", sh.PendingChoices)
	}
	if p, ok := findPending(sh, "spells:class:wizard", "prepared"); !ok || p.Remaining != 6 {
		t.Errorf("expected 6 prepared spells pending, got %+v", sh.PendingChoices)
	}

	found := false
	for _, r := range sh.Resources {
		if r.FeatureID == "arcane_recovery" && r.Max == 1 {
			found = true
		}
	}
	if !found {
		t.Errorf("arcane recovery resource missing: %+v", sh.Resources)
	}
}

func TestHomebrewPackOverridesExample(t *testing.T) {
	if _, err := os.Stat("content/example"); err != nil {
		t.Skip("content/example not found")
	}
	example := PackSource{Name: "example", FS: os.DirFS("content/example")}
	homebrew := memPack("homebrew", map[string]string{
		"items/dagger.json": `{"id":"dagger","name":"Dagger","kind":"weapon","weapon":{"category":"simple",
			"attack":{"damage_dice":"1d6","damage_type":"piercing","range_normal":5,"properties":["finesse","light","thrown"]}}}`,
	})
	lib := mustLoad(t, LoadOptions{}, example, homebrew)

	it, err := lib.Item("dagger")
	if err != nil || it.Weapon == nil || it.Weapon.Attack.DamageDice != "1d6" {
		t.Errorf("dagger = %+v (err %v), want the homebrew 1d6 version", it, err)
	}
	if !hasIssue(lib, SevWarning, "overrides") {
		t.Error("expected an override warning")
	}
	if lib.HasErrors() {
		dumpIssues(t, lib)
		t.Error("overriding should not produce errors")
	}
}

func TestFindPacksOrder(t *testing.T) {
	root := t.TempDir()
	write := func(name, packJSON string) {
		t.Helper()
		dir := filepath.Join(root, name)
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
		if packJSON != "" {
			if err := os.WriteFile(filepath.Join(dir, "pack.json"), []byte(packJSON), 0o644); err != nil {
				t.Fatal(err)
			}
		}
	}
	write("zeta", `{"id":"zeta"}`)
	write("alpha", "") // pack.json is optional
	write("core", `{"id":"core","load_order":-1}`)
	write("late", `{"id":"late","load_order":5}`)
	write("broken", `{not json`)
	write(".git", "")
	if err := os.WriteFile(filepath.Join(root, "notes.txt"), []byte("not a pack"), 0o644); err != nil {
		t.Fatal(err)
	}

	got, err := FindPacks(root)
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, d := range got {
		names = append(names, filepath.Base(d))
	}
	if want := []string{"core", "alpha", "broken", "zeta", "late"}; !slices.Equal(names, want) {
		t.Errorf("order = %v, want %v", names, want)
	}
}

func TestFindPacksProblems(t *testing.T) {
	if _, err := FindPacks(filepath.Join(t.TempDir(), "missing")); err == nil {
		t.Error("a missing folder should be an error")
	}
	if _, err := FindPacks(t.TempDir()); err == nil {
		t.Error("a folder with no packs should be an error")
	}
}

func TestLoadOrderIsAcceptedInPackJSON(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "pack.json"), []byte(`{"id":"p","load_order":2}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := LoadDirs(LoadOptions{Strict: true}, root); err != nil {
		t.Errorf("load_order should be a known pack.json field: %v", err)
	}
}

// ---------------------------------------------------------------------------
// Creatures
// ---------------------------------------------------------------------------

const owlJSON = `{"id":"owl","name":"Owl","size":"Tiny","type":"beast","tags":["familiar"],
	"abilities":{"str":3,"dex":13,"con":8,"int":2,"wis":12,"cha":7},
	"ac":{"base":11},"hp":{"base":1},"speeds":{"walk":5,"fly":60},
	"attacks":[{"name":"Talons","type":"action","reach":5,"to_hit":{"terms":[{"source":"mod.dex"},{"source":"pb"}]},
		"damage":{"base":1},"damage_type":"slashing"}]}`

func TestCreaturesLoad(t *testing.T) {
	lib := mustLoad(t, LoadOptions{}, memPack("p", map[string]string{
		"creatures/beasts/owl.json": owlJSON,
		"creatures/primal.json": `{"id":"beast_land","name":"Beast of the Land","size":"Medium","type":"beast",
			"abilities":{"str":14,"dex":14,"con":15,"int":8,"wis":14,"cha":11},
			"ac":{"base":13,"terms":[{"source":"owner.mod.wis"}]},
			"hp":{"base":5,"terms":[{"source":"owner.class_level.test"},{"source":"owner.class_level.test"},{"source":"owner.class_level.test"},{"source":"owner.class_level.test"},{"source":"owner.class_level.test"}]},
			"pb":{"terms":[{"source":"owner.pb"}]},"speeds":{"walk":40}}`,
		"classes/test.json": `{"id":"test","name":"Test","hit_die":8,"levels":[[]]}`,
	}))
	if lib.HasErrors() {
		dumpIssues(t, lib)
		t.Fatal("creatures should load without errors")
	}
	owl, err := lib.Creature("owl")
	if err != nil || owl.Name != "Owl" || owl.Speeds[SpeedFly] != 60 {
		t.Errorf("owl = %+v, %v; want Owl with fly 60", owl, err)
	}
	if n := lib.Counts()["creatures"]; n != 2 {
		t.Errorf("creatures count = %d, want 2", n)
	}
	if _, err := lib.Creature("nope"); err == nil {
		t.Error("an unknown creature should be an error")
	}
}

func TestCreatureValidation(t *testing.T) {
	cases := []struct {
		name, file, body, want string
	}{
		{"unknown field", "creatures/x.json", `{"id":"x","name":"X","abilities":{"str":10},"bogus":1}`, "bogus"},
		{"no abilities", "creatures/x.json", `{"id":"x","name":"X"}`, "abilities"},
		{"bad owner term", "creatures/x.json", `{"id":"x","name":"X","abilities":{"str":10},"ac":{"terms":[{"source":"owner.nope"}]}}`, "owner.nope"},
		{"bad attack dice", "creatures/x.json", `{"id":"x","name":"X","abilities":{"str":10},"attacks":[{"name":"Bite","type":"action","damage_dice":"lots","damage_type":"piercing"}]}`, "lots"},
		{"owner term in a feature", "features/x.json", `{"id":"x","name":"X","ac_formulas":[{"id":"f","name":"F","formula":{"terms":[{"source":"owner.pb"}]}}]}`, "owner.pb"},
		{"unknown granted creature", "features/x.json", `{"id":"x","name":"X","pets":{"creature_ids":["ghost"]}}`, "ghost"},
		{"unknown granted creature on a spell", "spells/x.json", `{"id":"x","name":"X","level":1,"pets":{"creature_ids":["ghost"]}}`, "ghost"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			lib := mustLoad(t, LoadOptions{}, memPack("p", map[string]string{tc.file: tc.body}))
			if !hasIssue(lib, SevError, tc.want) {
				dumpIssues(t, lib)
				t.Errorf("want an error mentioning %q", tc.want)
			}
		})
	}
}

func TestPetGrantsLoad(t *testing.T) {
	lib := mustLoad(t, LoadOptions{}, memPack("p", map[string]string{
		"creatures/owl.json": owlJSON,
		"features/x.json":    `{"id":"x","name":"X","pets":{"tags":["familiar"],"creature_ids":["owl"]}}`,
		"spells/ff.json":     `{"id":"find_familiar","name":"Find Familiar","level":1,"pets":{"tags":["familiar"]}}`,
	}))
	if lib.HasErrors() {
		dumpIssues(t, lib)
		t.Fatal("pet grants should load")
	}
	if f, _ := lib.Feature("x"); f.Pets == nil || f.Pets.CreatureIDs[0] != "owl" {
		t.Errorf("feature pets = %+v", f.Pets)
	}
	if s, _ := lib.Spell("find_familiar"); s.Pets == nil || s.Pets.Tags[0] != "familiar" {
		t.Errorf("spell pets = %+v", s.Pets)
	}
}

func TestLaterPackOverridesCreature(t *testing.T) {
	lib := mustLoad(t, LoadOptions{},
		memPack("a", map[string]string{"creatures/owl.json": owlJSON}),
		memPack("b", map[string]string{"creatures/owl.json": `{"id":"owl","name":"Big Owl","abilities":{"str":10}}`}))
	if owl, _ := lib.Creature("owl"); owl.Name != "Big Owl" {
		t.Errorf("owl name = %q, want Big Owl", owl.Name)
	}
	if !hasIssue(lib, SevWarning, "overrides the creature") {
		t.Error("want an override warning")
	}
}

func TestPetTargetsLoad(t *testing.T) {
	load := func(target string) *ContentLibrary {
		return mustLoad(t, LoadOptions{}, memPack("p", map[string]string{
			"creatures/owl.json": owlJSON,
			"features/x.json":    `{"id":"x","name":"X","modifiers":[{"target":"` + target + `","kind":"min","value":40}]}`,
		}))
	}
	if lib := load("pet.familiar.speed.fly"); len(lib.Issues()) != 0 {
		dumpIssues(t, lib)
		t.Error("a pet target for a known tag should load cleanly")
	}
	if lib := load("pet.dragonish.ac"); lib.HasErrors() || !hasIssue(lib, SevWarning, "dragonish") {
		dumpIssues(t, lib)
		t.Error("a pet target for a tag no creature has should be a warning")
	}
	if lib := load("pet.familiar.bogus"); !hasIssue(lib, SevError, "pet.familiar.bogus") {
		dumpIssues(t, lib)
		t.Error("a pet target with a bad inner target should be an error")
	}
}

func TestLoaderShapeValidation(t *testing.T) {
	const shape = `{"creature_tag":"wild_shape","class_id":"druid","temp_hp":{"base":0},"limits":[{"min_level":2,"known":4,"max_cr":"1/4"}]}`
	files := func(over map[string]string) map[string]string {
		m := map[string]string{
			"classes/druid.json":  `{"id":"druid","name":"Druid","hit_die":8,"levels":[[]]}`,
			"creatures/wolf.json": `{"id":"wolf","name":"Wolf","cr":"1/4","tags":["wild_shape"],"abilities":{"str":12}}`,
			"features/ws.json":    `{"id":"ws","name":"Wild Shape","origin":"feat","form":{"id":"wild_shape","name":"Wild Shape","no_cost":true,"shape":` + shape + `}}`,
		}
		for k, v := range over {
			m[k] = v
		}
		return m
	}
	feat := func(shapeJSON string) string {
		return `{"id":"ws","name":"Wild Shape","origin":"feat","form":{"id":"wild_shape","name":"Wild Shape","no_cost":true,"shape":` + shapeJSON + `}}`
	}

	t.Run("valid", func(t *testing.T) {
		lib := mustLoad(t, LoadOptions{Strict: true}, memPack("p", files(map[string]string{
			"features/lvl.json": `{"id":"lvl","name":"Lvl","origin":"feat","modifiers":[{"target":"shape.temp_hp","kind":"set","value_formula":{"base":0,"terms":[{"source":"class_level.druid","mul":3}]},"form":"wild_shape"}],
				"choices":[{"id":"c","prompt":"p","kind":"pick","count":1,"filter":{"type":"creature","tag":"wild_shape"}}]}`,
			"features/ac.json": `{"id":"ac","name":"AC","origin":"feat","ac_formulas":[{"id":"x","name":"X","form":"wild_shape","formula":{"base":10}}]}`,
			"features/soul.json": `{"id":"soul","name":"Soul","origin":"feat","modifiers":[{"target":"save.all","kind":"add","value_formula":{"base":0,"terms":[{"source":"attuned_items"}]}}]}`,
		})))
		for _, is := range lib.Issues() {
			t.Error(is)
		}
	})

	cases := []struct {
		name  string
		over  map[string]string
		subst string
	}{
		{"bad cr", map[string]string{"creatures/wolf.json": `{"id":"wolf","name":"Wolf","cr":"1/3","tags":["wild_shape"],"abilities":{"str":12}}`}, "must be 0, 1/8"},
		{"tagged without cr", map[string]string{"creatures/wolf.json": `{"id":"wolf","name":"Wolf","tags":["wild_shape"],"abilities":{"str":12}}`}, "needs a cr"},
		{"no limits", map[string]string{"features/ws.json": feat(`{"creature_tag":"wild_shape","class_id":"druid"}`)}, "limits"},
		{"bad class", map[string]string{"features/ws.json": feat(`{"creature_tag":"wild_shape","class_id":"nope","limits":[{"min_level":2,"known":4,"max_cr":"1/4"}]}`)}, "class_id"},
		{"bad max_cr", map[string]string{"features/ws.json": feat(`{"creature_tag":"wild_shape","class_id":"druid","limits":[{"min_level":2,"known":4,"max_cr":"big"}]}`)}, "max_cr"},
		{"no creature has tag", map[string]string{"features/ws.json": feat(`{"creature_tag":"moon","class_id":"druid","limits":[{"min_level":2,"known":4,"max_cr":"1/4"}]}`)}, "creature_tag"},
		{"bad value_formula", map[string]string{"features/m.json": `{"id":"m","name":"M","origin":"feat","modifiers":[{"target":"shape.temp_hp","kind":"set","value_formula":{"base":0,"terms":[{"source":"bogus"}]}}]}`}, "bogus"},
		{"attuned_items outside a modifier", map[string]string{"features/ac.json": `{"id":"ac","name":"AC","origin":"feat","ac_formulas":[{"id":"x","name":"X","formula":{"base":10,"terms":[{"source":"attuned_items"}]}}]}`}, "attuned_items"},
		{"bad ac form", map[string]string{"features/ac.json": `{"id":"ac","name":"AC","origin":"feat","ac_formulas":[{"id":"x","name":"X","form":"nope","formula":{"base":10}}]}`}, "nope"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := LoadPacks(LoadOptions{Strict: true}, memPack("p", files(tc.over)))
			if err == nil || !strings.Contains(err.Error(), tc.subst) {
				t.Errorf("want an error mentioning %q, got %v", tc.subst, err)
			}
		})
	}
}
