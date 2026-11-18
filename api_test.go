package character

// api_test.go - tests for api.go through net/http/httptest, using a fresh database and the
// example and classes content packs (tests skip themselves if those folders aren't there).
// Written without being able to run them: a failure may be a test mistake as much as a code bug.

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"
)

// ---------------------------------------------------------------------------
// Helpers
// ---------------------------------------------------------------------------

// testConfig is a working server configuration on a fresh database, with no content.
func testConfig(t *testing.T) (Config, *SQLiteStore) {
	t.Helper()
	db := newTestDB(t)
	seedSession(t, db, testOwner, testToken)
	return Config{Store: NewSQLiteStore(db), Auth: NewAuth(db, nil)}, NewSQLiteStore(db)
}

// seedSession makes token a valid session for the user, as if they had just signed in.
func seedSession(t *testing.T, db *sql.DB, userID, token string) {
	t.Helper()
	if _, err := db.Exec(`INSERT OR REPLACE INTO sessions (token_hash, user_id, expires_at, created_at) VALUES (?, ?, ?, ?)`,
		hashToken(token), userID, time.Now().Add(sessionLifetime).Unix(), time.Now().Unix()); err != nil {
		t.Fatal(err)
	}
}

func newTestServer(t *testing.T, mods ...func(*Config)) (*Server, *SQLiteStore) {
	t.Helper()
	lib := loadExample(t)
	cfg, store := testConfig(t)
	cfg.Library = lib
	for _, m := range mods {
		m(&cfg)
	}
	return NewServer(cfg), store
}

// call sends a request signed in as testOwner. body may be nil, a string of raw JSON, or any value to marshal.
func call(t *testing.T, h http.Handler, method, path string, body any) *httptest.ResponseRecorder {
	t.Helper()
	return callAs(t, h, testToken, method, path, body)
}

// callAs is call with a chosen bearer token; an empty token sends no Authorization header.
func callAs(t *testing.T, h http.Handler, token, method, path string, body any) *httptest.ResponseRecorder {
	t.Helper()
	var rd io.Reader
	switch b := body.(type) {
	case nil:
	case string:
		rd = strings.NewReader(b)
	default:
		data, err := json.Marshal(b)
		if err != nil {
			t.Fatal(err)
		}
		rd = bytes.NewReader(data)
	}
	req := httptest.NewRequest(method, path, rd)
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func into(t *testing.T, rec *httptest.ResponseRecorder, v any) {
	t.Helper()
	if err := json.Unmarshal(rec.Body.Bytes(), v); err != nil {
		t.Fatalf("response is not the expected JSON (%v): %s", err, rec.Body.String())
	}
}

func wantStatus(t *testing.T, rec *httptest.ResponseRecorder, status int) {
	t.Helper()
	if rec.Code != status {
		t.Fatalf("status = %d, want %d; body: %s", rec.Code, status, rec.Body.String())
	}
}

func wantError(t *testing.T, rec *httptest.ResponseRecorder, status int, code string) {
	t.Helper()
	wantStatus(t, rec, status)
	var e errorBody
	into(t, rec, &e)
	if e.Error.Code != code {
		t.Errorf("error code = %q, want %q (message: %s)", e.Error.Code, code, e.Error.Message)
	}
}

type envelope struct {
	Sheet   Sheet  `json:"sheet"`
	EntryID string `json:"entry_id"`
	Removed bool   `json:"removed"`
}

func post(t *testing.T, h http.Handler, path string, body any) envelope {
	t.Helper()
	rec := call(t, h, http.MethodPost, path, body)
	wantStatus(t, rec, http.StatusOK)
	var e envelope
	into(t, rec, &e)
	return e
}

func getChar(t *testing.T, h http.Handler, id string) Character {
	t.Helper()
	rec := call(t, h, http.MethodGet, "/api/characters/"+id, nil)
	wantStatus(t, rec, http.StatusOK)
	var c Character
	into(t, rec, &c)
	return c
}

func rogueFixture(id string) Character {
	return Character{
		ID: id, Name: "Mira",
		Abilities: map[Ability]AbilityScore{
			Str: {Score: 10}, Dex: {Score: 16}, Con: {Score: 14}, Int: {Score: 12}, Wis: {Score: 10}, Cha: {Score: 10},
		},
		Classes:   []ClassLevel{{ClassID: "rogue", SubclassID: "thief", Level: 5, RolledHP: []int{8, 5, 5, 5, 5}}},
		CurrentHP: 38,
		TempHP:    5,
		Selections: []Selection{
			{FeatureID: "class:rogue:start", ChoiceID: "skills", Picked: []string{"stealth", "perception", "acrobatics", "sleight_of_hand"}},
			{FeatureID: "rogue_expertise_1", ChoiceID: "expertise", Picked: []string{"stealth", "sleight_of_hand"}},
		},
	}
}

func wizardFixture(id string) Character {
	return Character{
		ID: id, Name: "Orsik",
		Abilities: map[Ability]AbilityScore{Int: {Score: 16}},
		Classes:   []ClassLevel{{ClassID: "wizard", Level: 5, RolledHP: []int{6, 4, 4, 4, 4}}},
		Spellbooks: map[string]SpellState{"class:wizard": {
			Cantrips: []string{"fire_bolt"},
			Book:     []string{"fireball"},
			Prepared: []string{"fireball"},
		}},
	}
}

func saveFixture(t *testing.T, store *SQLiteStore, c Character) {
	t.Helper()
	if _, err := store.Create(context.Background(), testOwner, c); err != nil {
		t.Fatal(err)
	}
}

// withVersion adds the character's current version to a PATCH body, as a client would.
func withVersion(t *testing.T, h http.Handler, id, patch string) string {
	t.Helper()
	var body map[string]any
	if err := json.Unmarshal([]byte(patch), &body); err != nil {
		t.Fatal(err)
	}
	body["version"] = getChar(t, h, id).Version
	data, err := json.Marshal(body)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

// ---------------------------------------------------------------------------
// Basics
// ---------------------------------------------------------------------------

func TestAPIHealthAndRuleset(t *testing.T) {
	srv, _ := newTestServer(t)
	rec := call(t, srv, http.MethodGet, "/api/health", nil)
	wantStatus(t, rec, http.StatusOK)

	rec = call(t, srv, http.MethodGet, "/api/ruleset", nil)
	wantStatus(t, rec, http.StatusOK)
	var r Ruleset
	into(t, rec, &r)
	if len(r.Currencies) != 5 || len(r.SlotTable) != 20 || len(r.PactTable) != 20 {
		t.Errorf("ruleset = %d currencies, %d slot rows, %d pact rows; want the defaults filled in (5, 20, 20)",
			len(r.Currencies), len(r.SlotTable), len(r.PactTable))
	}
}

func TestAPIRoutingErrors(t *testing.T) {
	srv, _ := newTestServer(t)
	wantError(t, call(t, srv, http.MethodGet, "/nope", nil), http.StatusNotFound, "not_found")
	wantError(t, call(t, srv, http.MethodGet, "/api", nil), http.StatusNotFound, "not_found")
	wantError(t, call(t, srv, http.MethodGet, "/api/unknown", nil), http.StatusNotFound, "not_found")

	rec := call(t, srv, http.MethodPost, "/api/health", nil)
	wantError(t, rec, http.StatusMethodNotAllowed, "method_not_allowed")
	if rec.Header().Get("Allow") != "GET" {
		t.Errorf("Allow = %q, want GET", rec.Header().Get("Allow"))
	}
	wantError(t, call(t, srv, http.MethodPost, "/api/characters/x/sheet", nil), http.StatusMethodNotAllowed, "method_not_allowed")
}

func TestAPICORS(t *testing.T) {
	const origin, other = "http://localhost:5173", "https://app.example.com"
	srv, _ := newTestServer(t, func(c *Config) { c.CORSOrigins = []string{origin, other} })
	withOrigin := func(method, path, o string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(method, path, nil)
		req.Header.Set("Origin", o)
		return serve(srv, req)
	}

	rec := withOrigin(http.MethodOptions, "/api/characters", origin)
	wantStatus(t, rec, http.StatusNoContent)
	if rec.Header().Get("Access-Control-Allow-Origin") != origin {
		t.Errorf("preflight headers = %v", rec.Header())
	}
	if !strings.Contains(rec.Header().Get("Access-Control-Allow-Headers"), "Authorization") {
		t.Errorf("the bearer header must be allowed: %v", rec.Header())
	}
	if rec := withOrigin(http.MethodGet, "/api/health", other); rec.Header().Get("Access-Control-Allow-Origin") != other {
		t.Error("each allowed origin should be echoed back, on normal responses too")
	}
	rec = withOrigin(http.MethodGet, "/api/health", "https://evil.example.com")
	if rec.Header().Get("Access-Control-Allow-Origin") != "" {
		t.Errorf("an origin not on the list was allowed: %v", rec.Header())
	}
	if rec.Header().Get("Vary") != "Origin" {
		t.Error("the response depends on the origin, so caches must be told")
	}

	any, _ := newTestServer(t, func(c *Config) { c.CORSOrigins = []string{"*"} })
	req := httptest.NewRequest(http.MethodGet, "/api/health", nil)
	req.Header.Set("Origin", other)
	if rec := serve(any, req); rec.Header().Get("Access-Control-Allow-Origin") != "*" {
		t.Errorf("headers = %v, want *", rec.Header())
	}

	plain, _ := newTestServer(t)
	req = httptest.NewRequest(http.MethodGet, "/api/health", nil)
	req.Header.Set("Origin", origin)
	if rec := serve(plain, req); rec.Header().Get("Access-Control-Allow-Origin") != "" {
		t.Error("no CORS headers should be sent when it isn't configured")
	}
}

// ---------------------------------------------------------------------------
// Characters
// ---------------------------------------------------------------------------

func TestAPICharacterLifecycle(t *testing.T) {
	srv, _ := newTestServer(t)

	rec := call(t, srv, http.MethodPost, "/api/characters", `{"name":"Mira","classes":[{"class_id":"rogue","level":1,"rolled_hp":[8]}]}`)
	wantStatus(t, rec, http.StatusCreated)
	var created Character
	into(t, rec, &created)
	if created.ID == "" || rec.Header().Get("Location") != "/api/characters/"+created.ID {
		t.Fatalf("created = %+v, Location %q; want a generated id and a matching Location", created, rec.Header().Get("Location"))
	}
	id := created.ID

	if got := getChar(t, srv, id); got.Name != "Mira" {
		t.Errorf("name = %q, want Mira", got.Name)
	}

	rec = call(t, srv, http.MethodGet, "/api/characters", nil)
	wantStatus(t, rec, http.StatusOK)
	var list []CharacterSummary
	into(t, rec, &list)
	if len(list) != 1 || list[0].ID != id || list[0].Level != 1 {
		t.Errorf("list = %+v, want the one character at level 1", list)
	}

	updated := created
	updated.Name = "Mira the Bold"
	rec = call(t, srv, http.MethodPut, "/api/characters/"+id, updated)
	wantStatus(t, rec, http.StatusOK)
	if getChar(t, srv, id).Name != "Mira the Bold" {
		t.Error("PUT should replace the character")
	}

	rec = call(t, srv, http.MethodPatch, "/api/characters/"+id, withVersion(t, srv, id, `{"inspiration": 2}`))
	wantStatus(t, rec, http.StatusOK)
	if got := getChar(t, srv, id); got.Inspiration != 2 || got.Name != "Mira the Bold" {
		t.Errorf("after PATCH: inspiration %d, name %q; want 2 and the name kept", got.Inspiration, got.Name)
	}

	rec = call(t, srv, http.MethodGet, "/api/characters/"+id+"/sheet", nil)
	wantStatus(t, rec, http.StatusOK)
	var sh Sheet
	into(t, rec, &sh)
	if sh.Level != 1 || sh.ProficiencyBonus != 2 {
		t.Errorf("sheet level %d, PB %d; want 1 and 2", sh.Level, sh.ProficiencyBonus)
	}

	wantStatus(t, call(t, srv, http.MethodDelete, "/api/characters/"+id, nil), http.StatusNoContent)
	wantError(t, call(t, srv, http.MethodGet, "/api/characters/"+id, nil), http.StatusNotFound, "not_found")
}

func TestAPICharacterErrors(t *testing.T) {
	srv, store := newTestServer(t)
	saveFixture(t, store, rogueFixture("exists"))

	wantError(t, call(t, srv, http.MethodGet, "/api/characters/a%20b", nil), http.StatusBadRequest, "invalid_id")
	wantError(t, call(t, srv, http.MethodGet, "/api/characters/missing", nil), http.StatusNotFound, "not_found")
	wantError(t, call(t, srv, http.MethodPost, "/api/characters", `{"name":"x","nmae":"typo"}`), http.StatusBadRequest, "bad_request")
	wantError(t, call(t, srv, http.MethodPost, "/api/characters", `{oops`), http.StatusBadRequest, "bad_request")
	wantError(t, call(t, srv, http.MethodPost, "/api/characters", ""), http.StatusBadRequest, "bad_request")
	wantError(t, call(t, srv, http.MethodPost, "/api/characters", `{"id":"exists","name":"dup"}`), http.StatusConflict, "already_exists")
	wantError(t, call(t, srv, http.MethodPost, "/api/characters", `{"id":"bad id"}`), http.StatusBadRequest, "invalid_id")
	wantError(t, call(t, srv, http.MethodPut, "/api/characters/exists", `{"id":"other"}`), http.StatusBadRequest, "bad_request")
	wantError(t, call(t, srv, http.MethodPut, "/api/characters/missing", `{"name":"x","version":1}`), http.StatusNotFound, "not_found")
	wantError(t, call(t, srv, http.MethodPatch, "/api/characters/exists", `{"inspiraton": 1}`), http.StatusBadRequest, "bad_request")
	wantError(t, call(t, srv, http.MethodPatch, "/api/characters/exists", `{"id": "other"}`), http.StatusBadRequest, "bad_request")
	wantError(t, call(t, srv, http.MethodDelete, "/api/characters/missing", nil), http.StatusNotFound, "not_found")
}

func TestAPISheetPreviewDoesNotSave(t *testing.T) {
	srv, store := newTestServer(t)
	rec := call(t, srv, http.MethodPost, "/api/sheet-preview", rogueFixture("preview"))
	wantStatus(t, rec, http.StatusOK)
	var sh Sheet
	into(t, rec, &sh)
	if sh.Level != 5 || sh.ProficiencyBonus != 3 {
		t.Errorf("preview level %d, PB %d; want 5 and 3", sh.Level, sh.ProficiencyBonus)
	}
	if list, _ := store.List(context.Background(), testOwner); len(list) != 0 {
		t.Errorf("a preview must not save anything: %+v", list)
	}
}

// ---------------------------------------------------------------------------
// Play actions
// ---------------------------------------------------------------------------

func TestAPIHPAndRest(t *testing.T) {
	srv, store := newTestServer(t)
	saveFixture(t, store, rogueFixture("r1")) // max HP 38, 38 current, 5 temp

	e := post(t, srv, "/api/characters/r1/hp", `{"damage": 10}`)
	if c := getChar(t, srv, "r1"); c.TempHP != 0 || c.CurrentHP != 33 {
		t.Errorf("after damage: temp %d, hp %d; want 0 and 33", c.TempHP, c.CurrentHP)
	}
	if e.Sheet.MaxHP != 38 {
		t.Errorf("sheet max HP = %d, want 38", e.Sheet.MaxHP)
	}

	post(t, srv, "/api/characters/r1/hp", `{"heal": 100}`)
	if c := getChar(t, srv, "r1"); c.CurrentHP != 38 {
		t.Errorf("heal should stop at max: hp %d", c.CurrentHP)
	}

	post(t, srv, "/api/characters/r1/hp", `{"set": 3}`)
	post(t, srv, "/api/characters/r1/rest", `{"type": "long"}`)
	if c := getChar(t, srv, "r1"); c.CurrentHP != 38 || c.TempHP != 0 {
		t.Errorf("long rest: hp %d, temp %d; want 38 and 0", c.CurrentHP, c.TempHP)
	}

	wantError(t, call(t, srv, http.MethodPost, "/api/characters/r1/hp", `{}`), http.StatusBadRequest, "bad_request")
	wantError(t, call(t, srv, http.MethodPost, "/api/characters/r1/hp", `{"damge": 3}`), http.StatusBadRequest, "bad_request")
	wantError(t, call(t, srv, http.MethodPost, "/api/characters/r1/rest", `{"type": "nap"}`), http.StatusBadRequest, "bad_request")
	wantError(t, call(t, srv, http.MethodPost, "/api/characters/nope/hp", `{"damage": 1}`), http.StatusNotFound, "not_found")
}

func TestAPISlotsAndResources(t *testing.T) {
	srv, store := newTestServer(t)
	saveFixture(t, store, wizardFixture("w1"))

	e := post(t, srv, "/api/characters/w1/spell-slots", `{"level": 1, "spend": 2}`)
	found := false
	for _, s := range e.Sheet.SpellSlots {
		if s.Level == 1 && s.Max == 4 && s.Used == 2 && s.Remaining == 2 {
			found = true
		}
	}
	if !found {
		t.Errorf("slots = %+v, want level 1 with 2 of 4 used", e.Sheet.SpellSlots)
	}

	e = post(t, srv, "/api/characters/w1/resources/arcane_recovery", `{"spend": 1}`)
	used := 0
	for _, r := range e.Sheet.Resources {
		if r.FeatureID == "arcane_recovery" {
			used = r.Used
		}
	}
	if used != 1 {
		t.Errorf("arcane recovery used = %d, want 1", used)
	}

	post(t, srv, "/api/characters/w1/rest", `{"type": "long"}`)
	c := getChar(t, srv, "w1")
	if len(c.SpellSlotsUsed) != 0 || c.ResourceUsed["arcane_recovery"] != 0 {
		t.Errorf("a long rest should restore slots and resources: %+v / %+v", c.SpellSlotsUsed, c.ResourceUsed)
	}

	wantError(t, call(t, srv, http.MethodPost, "/api/characters/w1/spell-slots", `{"level": 1}`), http.StatusBadRequest, "bad_request")
	wantStatus(t, call(t, srv, http.MethodGet, "/api/characters/w1/resources", nil), http.StatusNotFound)
}

func TestAPIConditionsSelectionsAndAcknowledgements(t *testing.T) {
	srv, store := newTestServer(t)
	saveFixture(t, store, rogueFixture("r1"))

	e := post(t, srv, "/api/characters/r1/conditions", `{"add": ["poisoned"]}`)
	if !e.Sheet.Skills["stealth"].Disadvantage {
		t.Error("poisoned should give disadvantage on ability checks")
	}
	e = post(t, srv, "/api/characters/r1/conditions", `{"remove": ["poisoned"]}`)
	if e.Sheet.Skills["stealth"].Disadvantage {
		t.Error("removing the condition should remove the disadvantage")
	}

	// Ability Score Improvement is a feat: pick it at the class feature, then spend its two points.
	// The feat's own choice belongs to this pick, so its feature id says where it came from.
	instance := "ability_score_improvement@rogue_asi_4:feat"
	picked := post(t, srv, "/api/characters/r1/selections", `{"feature_id":"rogue_asi_4","choice_id":"feat","picked":["ability_score_improvement"]}`)
	if p, ok := findPending(picked.Sheet, instance, "scores"); !ok || p.Remaining != 2 {
		t.Errorf("picking the feat should leave its two points pending under %q, got %+v", instance, picked.Sheet.PendingChoices)
	}
	before := post(t, srv, "/api/characters/r1/selections", `{"feature_id":"`+instance+`","choice_id":"scores","allocated":{"str":2}}`)
	if got := before.Sheet.Abilities[Str].Score; got != 12 {
		t.Errorf("Str = %d, want 12 after the improvement", got)
	}
	e = envelopeFrom(t, call(t, srv, http.MethodDelete, "/api/characters/r1/selections?feature_id="+instance+"&choice_id=scores", nil))
	if !e.Removed || e.Sheet.Abilities[Str].Score != 10 {
		t.Errorf("after delete: removed %v, Str %d; want true and 10", e.Removed, e.Sheet.Abilities[Str].Score)
	}
	wantError(t, call(t, srv, http.MethodDelete, "/api/characters/r1/selections?feature_id=x", nil), http.StatusBadRequest, "bad_request")

	post(t, srv, "/api/characters/r1/acknowledgements", `{"key":"over_cap:::5","note":"DM ok"}`)
	if c := getChar(t, srv, "r1"); len(c.Acknowledgements) != 1 || c.Acknowledgements[0].Note != "DM ok" {
		t.Errorf("acknowledgements = %+v", c.Acknowledgements)
	}
	e = envelopeFrom(t, call(t, srv, http.MethodDelete, "/api/characters/r1/acknowledgements?key=over_cap%3A%3A%3A5", nil))
	if !e.Removed {
		t.Error("the acknowledgement should have been removed")
	}
	wantError(t, call(t, srv, http.MethodDelete, "/api/characters/r1/acknowledgements", nil), http.StatusBadRequest, "bad_request")
}

func envelopeFrom(t *testing.T, rec *httptest.ResponseRecorder) envelope {
	t.Helper()
	wantStatus(t, rec, http.StatusOK)
	var e envelope
	into(t, rec, &e)
	return e
}

func TestAPIChoiceOptions(t *testing.T) {
	srv, store := newTestServer(t)
	saveFixture(t, store, rogueFixture("r1"))

	rec := call(t, srv, http.MethodGet, "/api/characters/r1/choice-options?feature_id=class:rogue:start&choice_id=skills", nil)
	wantStatus(t, rec, http.StatusOK)
	var opts []EligibleOption
	into(t, rec, &opts)
	if len(opts) != 10 {
		t.Errorf("starting skill options = %d, want the rogue's 10", len(opts))
	}

	rec = call(t, srv, http.MethodGet, "/api/characters/r1/choice-options?feature_id=rogue_asi_4&choice_id=feat", nil)
	wantStatus(t, rec, http.StatusOK)
	into(t, rec, &opts)
	// Fighting Style feats aren't general feats: they're only offered through a Fighting Style feature.
	wantFeats := []string{"ability_score_improvement", "alert", "crossbow_expert", "crossbow_expert_legacy", "dual_wielder", "gunner", "healer", "lucky", "musician", "sentinel", "skilled", "tough", "war_caster", "watchful"}
	if len(opts) != len(wantFeats) {
		t.Fatalf("feat options = %+v, want %v", opts, wantFeats)
	}
	for i, id := range wantFeats { // sorted by name
		if opts[i].OptionID != id || !opts[i].Eligible {
			t.Errorf("feat option %d = %+v, want %s, eligible", i, opts[i], id)
		}
	}

	// A repeatable feat's own choice can be asked about by its instance id.
	rec = call(t, srv, http.MethodGet, "/api/characters/r1/choice-options?feature_id=ability_score_improvement@rogue_asi_4:feat&choice_id=scores", nil)
	wantStatus(t, rec, http.StatusOK)
	into(t, rec, &opts)
	if len(opts) != 6 {
		t.Errorf("ability score options = %d, want the six abilities", len(opts))
	}

	wantError(t, call(t, srv, http.MethodGet, "/api/characters/r1/choice-options?feature_id=x", nil), http.StatusBadRequest, "bad_request")
	wantError(t, call(t, srv, http.MethodGet, "/api/characters/r1/choice-options?feature_id=nope&choice_id=x", nil), http.StatusNotFound, "not_found")
}

func TestAPILevelUp(t *testing.T) {
	srv, _ := newTestServer(t)
	rec := call(t, srv, http.MethodPost, "/api/characters", `{"id":"new","name":"Newbie"}`)
	wantStatus(t, rec, http.StatusCreated)

	e := post(t, srv, "/api/characters/new/level-up", `{"class_id":"rogue"}`)
	if e.Sheet.Level != 1 {
		t.Errorf("sheet level = %d, want 1", e.Sheet.Level)
	}
	post(t, srv, "/api/characters/new/level-up", `{"class_id":"rogue"}`)
	post(t, srv, "/api/characters/new/level-up", `{"class_id":"rogue","hp":{"method":"manual","value":7}}`)
	post(t, srv, "/api/characters/new/level-up", `{"class_id":"rogue","hp":{"method":"roll"}}`)

	c := getChar(t, srv, "new")
	if len(c.Classes) != 1 || c.Classes[0].Level != 4 {
		t.Fatalf("classes = %+v, want rogue 4", c.Classes)
	}
	hp := c.Classes[0].RolledHP
	if hp[0] != 8 || hp[1] != 5 || hp[2] != 7 || hp[3] < 1 || hp[3] > 8 {
		t.Errorf("rolled hp = %v, want 8 (first level max), 5 (average), 7 (manual) and a d8 roll", hp)
	}

	wantError(t, call(t, srv, http.MethodPost, "/api/characters/new/level-up", `{"class_id":"no_such_class"}`), http.StatusBadRequest, "bad_request")
}

// ---------------------------------------------------------------------------
// Inventory and coins
// ---------------------------------------------------------------------------

func TestAPIInventoryFlow(t *testing.T) {
	srv, store := newTestServer(t)
	saveFixture(t, store, Character{ID: "inv", Name: "Packrat", Abilities: map[Ability]AbilityScore{Str: {Score: 10}}})

	bp := post(t, srv, "/api/characters/inv/inventory", `{"item_id":"backpack"}`).EntryID
	rations := post(t, srv, "/api/characters/inv/inventory", `{"item_id":"rations","quantity":3,"container":"`+bp+`"}`).EntryID
	if bp == "" || rations == "" {
		t.Fatal("adding items should return entry ids")
	}

	e := post(t, srv, "/api/characters/inv/inventory", `{"item_id":"rations"}`) // goes to the top level, not into the pack
	if e.EntryID == rations {
		t.Error("an item in a different container should not merge into the stack inside the pack")
	}
	sh := e.Sheet
	if len(sh.Inventory) != 3 || !approxF(sh.Carry.Weight, 5+3*2+2) {
		t.Errorf("inventory %d entries, weight %v; want 3 entries and 13", len(sh.Inventory), sh.Carry.Weight)
	}

	// Move one ration out of the pack: a split creates a new entry.
	moved := post(t, srv, "/api/characters/inv/inventory/"+rations+"/move", `{"container":"","quantity":1}`)
	if moved.EntryID == rations || moved.EntryID == "" {
		t.Errorf("a partial move should return the new entry's id, got %q", moved.EntryID)
	}

	used := post(t, srv, "/api/characters/inv/inventory/"+rations+"/quantity", `{"delta":-2}`)
	if !used.Removed {
		t.Error("using up the rest of the stack should remove the entry")
	}

	// Patch an entry's state and see it on the sheet.
	rec := call(t, srv, http.MethodPatch, "/api/characters/inv/inventory/"+bp, `{"equipped": true, "notes": "my pack"}`)
	wantStatus(t, rec, http.StatusOK)
	var patched envelope
	into(t, rec, &patched)
	foundPack := false
	for _, v := range patched.Sheet.Inventory {
		if v.EntryID == bp && v.Equipped && v.Notes == "my pack" {
			foundPack = true
		}
	}
	if !foundPack {
		t.Errorf("the patched pack should show as equipped with its note: %+v", patched.Sheet.Inventory)
	}

	wantError(t, call(t, srv, http.MethodPatch, "/api/characters/inv/inventory/"+bp, `{"quantity": 9}`), http.StatusBadRequest, "bad_request")
	wantError(t, call(t, srv, http.MethodPatch, "/api/characters/inv/inventory/nope", `{"notes": "x"}`), http.StatusNotFound, "not_found")
	wantError(t, call(t, srv, http.MethodPost, "/api/characters/inv/inventory", `{"item_id": "nope"}`), http.StatusBadRequest, "bad_request")
	wantError(t, call(t, srv, http.MethodPost, "/api/characters/inv/inventory", `{"item_id": "rope_hempen", "container": "nope"}`), http.StatusBadRequest, "bad_request")
	wantError(t, call(t, srv, http.MethodPost, "/api/characters/inv/inventory", `{"item_id": "rope_hempen", "custom": {"name": "x"}}`), http.StatusBadRequest, "bad_request")
	wantError(t, call(t, srv, http.MethodDelete, "/api/characters/inv/inventory/nope", nil), http.StatusNotFound, "not_found")

	// Deleting a container moves what was inside it to the top level.
	rope := post(t, srv, "/api/characters/inv/inventory", `{"item_id":"rope_hempen","container":"`+bp+`"}`).EntryID
	wantStatus(t, call(t, srv, http.MethodDelete, "/api/characters/inv/inventory/"+bp, nil), http.StatusOK)
	sawRope := false
	for _, e := range getChar(t, srv, "inv").Inventory {
		if e.ID == bp {
			t.Error("the backpack should be gone")
		}
		if e.ID == rope {
			sawRope = true
			if e.Container != "" {
				t.Errorf("the rope should be at the top level, but is in %q", e.Container)
			}
		}
	}
	if !sawRope {
		t.Error("the rope should have survived the pack being deleted")
	}
}

func TestAPICustomItemsAndBags(t *testing.T) {
	srv, store := newTestServer(t)
	saveFixture(t, store, Character{ID: "c", Name: "Bagger", Abilities: map[Ability]AbilityScore{Str: {Score: 10}}})

	// A one-off custom item with its own effect.
	charm := post(t, srv, "/api/characters/c/inventory",
		`{"custom":{"name":"Strange Charm","kind":"other","weight":0.5,"modifiers":[{"target":"ac","kind":"add","value":1}]}}`).EntryID
	if charm == "" {
		t.Fatal("a custom item should get an entry id")
	}

	e := envelopeFrom(t, call(t, srv, http.MethodPatch, "/api/characters/c/inventory/"+charm, `{"equipped": true}`))
	if e.Sheet.AC != 11 { // 10 + Dex 0 + the charm
		t.Errorf("AC = %d, want 11 with the charm equipped", e.Sheet.AC)
	}
	sawCharm := false
	for _, v := range e.Sheet.Inventory {
		if v.EntryID == charm && v.Custom && v.Name == "Strange Charm" {
			sawCharm = true
		}
	}
	if !sawCharm {
		t.Errorf("the custom item should appear on the sheet: %+v", e.Sheet.Inventory)
	}

	// A Bag of Holding: what's inside it adds no weight.
	bag := post(t, srv, "/api/characters/c/inventory", `{"item_id":"bag_of_holding"}`).EntryID
	e = post(t, srv, "/api/characters/c/inventory", `{"item_id":"rope_hempen","quantity":3,"container":"`+bag+`"}`)
	if !approxF(e.Sheet.Carry.Weight, 15.5) { // charm 0.5 + bag 15; the rope inside is weightless
		t.Errorf("weight = %v, want 15.5", e.Sheet.Carry.Weight)
	}
}

func TestAPICoins(t *testing.T) {
	srv, store := newTestServer(t)
	saveFixture(t, store, Character{ID: "c", Name: "Rich"})

	e := post(t, srv, "/api/characters/c/coins", `{"gain": {"gp": 10}}`)
	if e.Sheet.Wallet.Total != 1000 {
		t.Errorf("wallet total = %d, want 1000", e.Sheet.Wallet.Total)
	}
	e = post(t, srv, "/api/characters/c/coins", `{"spend": {"gp": 3}}`)
	if e.Sheet.Wallet.Total != 700 {
		t.Errorf("wallet total = %d, want 700", e.Sheet.Wallet.Total)
	}
	post(t, srv, "/api/characters/c/coins", `{"convert": {"from": "gp", "to": "sp", "amount": 1}}`)
	if c := getChar(t, srv, "c"); c.Coins["gp"] != 6 || c.Coins["sp"] != 10 {
		t.Errorf("coins = %v, want 6 gp and 10 sp", c.Coins)
	}

	// Spending coins you don't have goes negative and warns, rather than failing.
	e = post(t, srv, "/api/characters/c/coins", `{"spend": {"pp": 1}}`)
	if e.Sheet.Wallet.Total != -300 {
		t.Errorf("wallet total = %d, want -300", e.Sheet.Wallet.Total)
	}
	warned := false
	for _, w := range e.Sheet.Warnings {
		if w.Code == WarnNegativeCoins {
			warned = true
		}
	}
	if !warned {
		t.Errorf("expected a negative_coins warning, got %+v", e.Sheet.Warnings)
	}

	wantError(t, call(t, srv, http.MethodPost, "/api/characters/c/coins", `{"convert": {"from": "sp", "to": "gp", "amount": 5}}`), http.StatusBadRequest, "bad_conversion")
	wantError(t, call(t, srv, http.MethodPost, "/api/characters/c/coins", `{"gain": {"zorkmid": 1}}`), http.StatusBadRequest, "bad_request")
	wantError(t, call(t, srv, http.MethodPost, "/api/characters/c/coins", `{"gain": {"gp": 1}, "spend": {"gp": 1}}`), http.StatusBadRequest, "bad_request")
	wantError(t, call(t, srv, http.MethodPost, "/api/characters/c/coins", `{}`), http.StatusBadRequest, "bad_request")
	wantError(t, call(t, srv, http.MethodPost, "/api/characters/c/coins", `{"gian": {"gp": 1}}`), http.StatusBadRequest, "bad_request")
}

// ---------------------------------------------------------------------------
// Content
// ---------------------------------------------------------------------------

func TestAPIContent(t *testing.T) {
	srv, _ := newTestServer(t)

	rec := call(t, srv, http.MethodGet, "/api/content", nil)
	wantStatus(t, rec, http.StatusOK)
	var overview struct {
		Counts   map[string]int `json:"counts"`
		Issues   []Issue        `json:"issues"`
		Errors   int            `json:"errors"`
		Warnings int            `json:"warnings"`
	}
	into(t, rec, &overview)
	if overview.Counts["classes"] != 11 || overview.Counts["skills"] != 18 || overview.Errors != 0 {
		t.Errorf("overview = %+v, want 11 classes, 18 skills and no errors", overview)
	}

	rec = call(t, srv, http.MethodGet, "/api/content/classes", nil)
	wantStatus(t, rec, http.StatusOK)
	var classes []ContentSummary
	into(t, rec, &classes)
	if len(classes) != 11 || classes[0].ID != "barbarian" || classes[1].ID != "bard" || classes[2].ID != "cleric" || classes[3].ID != "druid" || classes[4].ID != "fighter" || classes[5].ID != "monk" || classes[6].ID != "ranger" || classes[7].ID != "rogue" || classes[8].ID != "sorcerer" || classes[9].ID != "warlock" || classes[10].ID != "wizard" {
		t.Errorf("classes = %+v, want barbarian, bard, cleric, druid, fighter, monk, ranger, rogue, sorcerer, warlock and wizard sorted by id", classes)
	}

	rec = call(t, srv, http.MethodGet, "/api/content/classes/rogue", nil)
	wantStatus(t, rec, http.StatusOK)
	var rogue Class
	into(t, rec, &rogue)
	if rogue.HitDie != 8 || rogue.SubclassLevel != 3 {
		t.Errorf("rogue = %+v, want hit die 8 and subclass level 3", rogue)
	}

	rec = call(t, srv, http.MethodGet, "/api/content/skills", nil)
	var skills []ContentSummary
	into(t, rec, &skills)
	if len(skills) != 18 {
		t.Errorf("skills = %d, want 18", len(skills))
	}

	wantError(t, call(t, srv, http.MethodGet, "/api/content/widgets", nil), http.StatusNotFound, "not_found")
	wantError(t, call(t, srv, http.MethodGet, "/api/content/classes/no_such_class", nil), http.StatusNotFound, "not_found")
	wantError(t, call(t, srv, http.MethodPost, "/api/content/classes", nil), http.StatusMethodNotAllowed, "method_not_allowed")
	wantError(t, call(t, srv, http.MethodPost, "/api/content/reload", nil), http.StatusNotImplemented, "not_supported")
}

func TestAPIReloadSwapsContent(t *testing.T) {
	example := loadExample(t)
	cfg, _ := testConfig(t)
	cfg.Library = newContentLibrary() // starts empty
	cfg.Reload = func() (*ContentLibrary, error) { return example, nil }
	srv := NewServer(cfg)

	rec := call(t, srv, http.MethodGet, "/api/content/classes", nil)
	var before []ContentSummary
	into(t, rec, &before)
	if len(before) != 0 {
		t.Fatalf("the server should start with no classes, got %+v", before)
	}

	wantStatus(t, call(t, srv, http.MethodPost, "/api/content/reload", nil), http.StatusOK)

	rec = call(t, srv, http.MethodGet, "/api/content/classes", nil)
	var after []ContentSummary
	into(t, rec, &after)
	if len(after) != 11 {
		t.Errorf("after reload: %+v, want 11 classes", after)
	}
}

func TestAPIFailedReloadKeepsOldContent(t *testing.T) {
	cfg, _ := testConfig(t)
	cfg.Library = loadExample(t)
	cfg.Reload = func() (*ContentLibrary, error) { return nil, errors.New("boom") }
	srv := NewServer(cfg)
	rec := call(t, srv, http.MethodPost, "/api/content/reload", nil)
	wantError(t, rec, http.StatusInternalServerError, "reload_failed")
	if !strings.Contains(rec.Body.String(), "boom") {
		t.Errorf("the failure reason should be reported: %s", rec.Body.String())
	}

	rec = call(t, srv, http.MethodGet, "/api/content/classes", nil)
	var classes []ContentSummary
	into(t, rec, &classes)
	if len(classes) != 11 {
		t.Errorf("a failed reload must leave the old content in place, got %+v", classes)
	}
}

// ---------------------------------------------------------------------------
// Concurrency
// ---------------------------------------------------------------------------

func TestAPIActionsOnOneCharacterAreSerialised(t *testing.T) {
	srv, store := newTestServer(t)
	saveFixture(t, store, Character{ID: "busy", Name: "Busy"})

	const n = 25
	var wg sync.WaitGroup
	for i := 0; i < n; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			rec := call(t, srv, http.MethodPost, "/api/characters/busy/coins", `{"gain":{"gp":1}}`)
			if rec.Code != http.StatusOK {
				t.Errorf("status = %d: %s", rec.Code, rec.Body.String())
			}
		}()
	}
	wg.Wait()

	if got := getChar(t, srv, "busy").Coins["gp"]; got != n {
		t.Errorf("gp = %d, want %d: concurrent actions must not overwrite each other", got, n)
	}
}

func approxF(a, b float64) bool {
	d := a - b
	return d < 0.0001 && d > -0.0001
}

func TestAPIPortraitURL(t *testing.T) {
	srv, _ := newTestServer(t)
	wantStatus(t, call(t, srv, http.MethodPost, "/api/characters", `{"id":"p1","name":"Pic"}`), http.StatusCreated)

	rec := call(t, srv, http.MethodPatch, "/api/characters/p1", withVersion(t, srv, "p1", `{"portrait_url":"https://example.com/mira.png"}`))
	wantStatus(t, rec, http.StatusOK)
	var c Character
	into(t, rec, &c)
	if c.PortraitURL != "https://example.com/mira.png" {
		t.Errorf("portrait_url = %q after PATCH", c.PortraitURL)
	}

	var list []CharacterSummary
	into(t, call(t, srv, http.MethodGet, "/api/characters", nil), &list)
	if len(list) != 1 || list[0].PortraitURL != "https://example.com/mira.png" {
		t.Errorf("the character list should carry the portrait: %+v", list)
	}

	for _, bad := range []string{"javascript:alert(1)", "data:image/png;base64,AAAA", "/local/path.png", "https://"} {
		body, _ := json.Marshal(map[string]string{"portrait_url": bad})
		wantError(t, call(t, srv, http.MethodPatch, "/api/characters/p1", withVersion(t, srv, "p1", string(body))), http.StatusBadRequest, "bad_request")
	}
	wantError(t, call(t, srv, http.MethodPost, "/api/characters", `{"id":"p2","portrait_url":"ftp://x/y.png"}`), http.StatusBadRequest, "bad_request")

	// A rejected change leaves the stored link alone, and null clears it.
	into(t, call(t, srv, http.MethodGet, "/api/characters/p1", nil), &c)
	if c.PortraitURL != "https://example.com/mira.png" {
		t.Errorf("a rejected PATCH changed portrait_url to %q", c.PortraitURL)
	}
	rec = call(t, srv, http.MethodPatch, "/api/characters/p1", withVersion(t, srv, "p1", `{"portrait_url":null}`))
	wantStatus(t, rec, http.StatusOK)
	c = Character{}
	into(t, rec, &c)
	if c.PortraitURL != "" {
		t.Errorf("portrait_url = %q after clearing it", c.PortraitURL)
	}
}

func TestAPIDetailsPatchOneFieldAtATime(t *testing.T) {
	srv, _ := newTestServer(t)
	wantStatus(t, call(t, srv, http.MethodPost, "/api/characters",
		`{"id":"d1","details":{"alignment":"Chaotic Good","bonds":"Baba (mentor)"}}`), http.StatusCreated)

	rec := call(t, srv, http.MethodPatch, "/api/characters/d1", withVersion(t, srv, "d1", `{"details":{"faith":"Mielikki","bonds":null}}`))
	wantStatus(t, rec, http.StatusOK)
	var c Character
	into(t, rec, &c)
	want := Details{Alignment: "Chaotic Good", Faith: "Mielikki"}
	if c.Details != want {
		t.Errorf("details = %+v, want %+v: a PATCH changes only the fields it names", c.Details, want)
	}
	wantError(t, call(t, srv, http.MethodPatch, "/api/characters/d1", `{"details":{"eye":"yellow"}}`), http.StatusBadRequest, "bad_request")
}

// ---------------------------------------------------------------------------
// Versions
// ---------------------------------------------------------------------------

func TestAPIStaleWritesAreConflicts(t *testing.T) {
	srv, store := newTestServer(t)
	saveFixture(t, store, rogueFixture("r1"))

	stale := getChar(t, srv, "r1")
	if stale.Version != 1 {
		t.Fatalf("version = %d, want 1", stale.Version)
	}
	rec := call(t, srv, http.MethodPatch, "/api/characters/r1", `{"inspiration":1,"version":1}`)
	wantStatus(t, rec, http.StatusOK)
	var c Character
	into(t, rec, &c)
	if c.Version != 2 {
		t.Errorf("version after PATCH = %d, want 2", c.Version)
	}

	wantError(t, call(t, srv, http.MethodPatch, "/api/characters/r1", `{"inspiration":2,"version":1}`), http.StatusConflict, "version_conflict")
	stale.Name = "Overwritten"
	wantError(t, call(t, srv, http.MethodPut, "/api/characters/r1", stale), http.StatusConflict, "version_conflict")

	if got := getChar(t, srv, "r1"); got.Name != "Mira" || got.Inspiration != 1 || got.Version != 2 {
		t.Errorf("a conflict must change nothing: %+v", got)
	}
}

func TestAPIWritesRequireAVersion(t *testing.T) {
	srv, store := newTestServer(t)
	saveFixture(t, store, Character{ID: "c", Name: "C"})
	for _, body := range []string{`{"name":"x"}`, `{"name":"x","version":null}`, `{"name":"x","version":0}`} {
		wantError(t, call(t, srv, http.MethodPatch, "/api/characters/c", body), http.StatusBadRequest, "bad_request")
		wantError(t, call(t, srv, http.MethodPut, "/api/characters/c", body), http.StatusBadRequest, "bad_request")
	}
	if got := getChar(t, srv, "c"); got.Name != "C" || got.Version != 1 {
		t.Errorf("a refused write must change nothing: %+v", got)
	}
}

func TestAPIVersionComesBackEverywhere(t *testing.T) {
	srv, store := newTestServer(t)
	saveFixture(t, store, rogueFixture("r1"))

	var sh Sheet
	into(t, call(t, srv, http.MethodGet, "/api/characters/r1/sheet", nil), &sh)
	if sh.Version != 1 {
		t.Errorf("sheet version = %d, want 1", sh.Version)
	}
	e := post(t, srv, "/api/characters/r1/hp", `{"damage": 1}`)
	if e.Sheet.Version != 2 {
		t.Errorf("an action's sheet has version %d, want 2", e.Sheet.Version)
	}
	// The version from an action is good for the next edit, with no refetch.
	body := fmt.Sprintf(`{"inspiration":1,"version":%d}`, e.Sheet.Version)
	wantStatus(t, call(t, srv, http.MethodPatch, "/api/characters/r1", body), http.StatusOK)

	var created Character
	rec := call(t, srv, http.MethodPost, "/api/characters", `{"name":"New","version":50}`)
	wantStatus(t, rec, http.StatusCreated)
	into(t, rec, &created)
	if created.Version != 1 {
		t.Errorf("a created character is at version %d, want 1 whatever the body says", created.Version)
	}
}

func TestAPIInternalErrorsDontLeakDetails(t *testing.T) {
	cfg, _ := testConfig(t)
	srv := NewServer(cfg)
	cfg.Auth.db.Close() // every query now fails, with a message that names the database
	rec := call(t, srv, http.MethodGet, "/api/characters", nil)
	wantError(t, rec, http.StatusInternalServerError, "internal")
	if strings.Contains(rec.Body.String(), "database") || strings.Contains(rec.Body.String(), "sql") {
		t.Errorf("the response gives away internal details: %s", rec.Body.String())
	}
}

// newRequest builds a request with a raw Authorization header, for testing malformed ones.
func newRequest(method, path, authorization string) *http.Request {
	req := httptest.NewRequest(method, path, nil)
	if authorization != "" {
		req.Header.Set("Authorization", authorization)
	}
	return req
}

func serve(h http.Handler, req *http.Request) *httptest.ResponseRecorder {
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

// ---------------------------------------------------------------------------
// Pets
// ---------------------------------------------------------------------------

func petsPack(t *testing.T) *ContentLibrary {
	t.Helper()
	lib := mustLoad(t, LoadOptions{}, memPack("p", map[string]string{
		"creatures/owl.json": owlJSON,
		"classes/mage.json": `{"id":"mage","name":"Mage","hit_die":6,"levels":[[]],
			"spellcasting":{"ability":"int","divisor":1}}`,
		"spells/ff.json": `{"id":"find_familiar","name":"Find Familiar","level":1,"pets":{"tags":["familiar"]}}`,
	}))
	if lib.HasErrors() {
		dumpIssues(t, lib)
		t.Fatal("the pets pack should load")
	}
	return lib
}

func TestAPIPetsFlow(t *testing.T) {
	srv, store := newTestServer(t, func(cfg *Config) { cfg.Library = petsPack(t) })
	c := Character{ID: "m1", Name: "Mage", Classes: []ClassLevel{{ClassID: "mage", Level: 1, RolledHP: []int{6}}},
		Abilities:  map[Ability]AbilityScore{Int: {Score: 16}},
		Spellbooks: map[string]SpellState{"class:mage": {Known: []string{"find_familiar"}}}}
	saveFixture(t, store, c)

	rec := call(t, srv, http.MethodPost, "/api/characters/m1/pets", `{"creature_id":"owl","source_id":"find_familiar","name":"Hoot"}`)
	wantStatus(t, rec, http.StatusOK)
	var added struct {
		Sheet Sheet  `json:"sheet"`
		PetID string `json:"pet_id"`
	}
	into(t, rec, &added)
	if added.PetID == "" || len(added.Sheet.Pets) != 1 || added.Sheet.Pets[0].MaxHP != 1 || len(added.Sheet.Pets[0].Warnings) != 0 {
		t.Fatalf("add: %+v", added)
	}
	pet := "/api/characters/m1/pets/" + added.PetID

	rec = call(t, srv, http.MethodPatch, pet, `{"name":"Hooty"}`)
	wantStatus(t, rec, http.StatusOK)
	if got := getChar(t, srv, "m1").Pets[0].Name; got != "Hooty" {
		t.Errorf("name = %q", got)
	}

	e := post(t, srv, pet+"/hp", `{"damage": 5}`)
	if e.Sheet.Pets[0].Status != PetDead || e.Sheet.Pets[0].CurrentHP != 0 {
		t.Errorf("after damage: %+v", e.Sheet.Pets[0])
	}
	e = post(t, srv, pet+"/conditions", `{"add":["prone"]}`)
	if len(e.Sheet.Pets[0].Conditions) != 1 {
		t.Errorf("conditions = %v", e.Sheet.Pets[0].Conditions)
	}
	wantStatus(t, call(t, srv, http.MethodPatch, pet, `{"status":"dismissed"}`), http.StatusOK)
	post(t, srv, "/api/characters/m1/hp", `{"set": 1}`)
	e = post(t, srv, "/api/characters/m1/rest", `{"type":"long"}`)
	if p := e.Sheet.Pets[0]; p.CurrentHP != 1 || p.Status != PetDismissed {
		t.Errorf("after a long rest: %+v", p)
	}

	wantError(t, call(t, srv, http.MethodPatch, "/api/characters/m1/pets/nope", `{}`), http.StatusNotFound, "not_found")
	wantError(t, call(t, srv, http.MethodPost, "/api/characters/m1/pets", `{"creature_id":"owl","oops":1}`), http.StatusBadRequest, "bad_request")
	wantError(t, call(t, srv, http.MethodPost, "/api/characters/m1/pets", `{"creature_id":"ghost","source_id":"find_familiar"}`), http.StatusBadRequest, "bad_request")
	wantError(t, call(t, srv, http.MethodPut, pet, `{}`), http.StatusMethodNotAllowed, "method_not_allowed")
	wantError(t, call(t, srv, http.MethodGet, "/api/characters/m1/pets", nil), http.StatusMethodNotAllowed, "method_not_allowed")
	wantError(t, call(t, srv, http.MethodPost, pet+"/fly", `{}`), http.StatusNotFound, "not_found")

	wantStatus(t, call(t, srv, http.MethodDelete, pet, nil), http.StatusOK)
	if n := len(getChar(t, srv, "m1").Pets); n != 0 {
		t.Errorf("pets after delete = %d", n)
	}

	rec = call(t, srv, http.MethodGet, "/api/content/creatures", nil)
	wantStatus(t, rec, http.StatusOK)
	var list []ContentSummary
	into(t, rec, &list)
	if len(list) != 1 || list[0].ID != "owl" || len(list[0].Tags) != 1 {
		t.Errorf("creatures = %+v", list)
	}
	rec = call(t, srv, http.MethodGet, "/api/content/creatures/owl", nil)
	wantStatus(t, rec, http.StatusOK)
	var owl Creature
	into(t, rec, &owl)
	if owl.Name != "Owl" {
		t.Errorf("owl = %+v", owl)
	}
}

// ---------------------------------------------------------------------------
// Forms
// ---------------------------------------------------------------------------

func TestAPIForms(t *testing.T) {
	lib := mustLoad(t, LoadOptions{}, memPack("p", map[string]string{
		"features/rager.json": `{"id":"rager","name":"Rager","origin":"feat","form":{"id":"rage","name":"Rage"},
			"resource":{"name":"Rage","max":2,"recharge":"long_rest"}}`,
	}))
	if lib.HasErrors() {
		dumpIssues(t, lib)
		t.Fatal("the forms pack should load")
	}
	srv, store := newTestServer(t, func(cfg *Config) { cfg.Library = lib })
	saveFixture(t, store, Character{ID: "r1", Name: "Rager", FeatureIDs: []string{"rager"}})
	path := "/api/characters/r1/forms"

	e := post(t, srv, path, `{"start":{"id":"rage"}}`)
	if len(e.Sheet.Forms) != 1 || !e.Sheet.Forms[0].Active {
		t.Fatalf("forms after start: %+v", e.Sheet.Forms)
	}
	wantError(t, call(t, srv, http.MethodPost, path, `{"start":{"id":"rage"}}`), http.StatusBadRequest, "bad_request")
	wantError(t, call(t, srv, http.MethodPost, path, `{"start":{"id":"nope"}}`), http.StatusBadRequest, "bad_request")

	e = post(t, srv, path, `{"end":"rage"}`)
	if e.Sheet.Forms[0].Active {
		t.Errorf("form still active after end: %+v", e.Sheet.Forms[0])
	}
	post(t, srv, "/api/characters/r1/resources/rager", `{"spend": 1}`) // the second use is gone
	wantError(t, call(t, srv, http.MethodPost, path, `{"start":{"id":"rage"}}`), http.StatusConflict, "no_uses")
	e = post(t, srv, path, `{"start":{"id":"rage","free":true}}`)
	if !e.Sheet.Forms[0].Active {
		t.Errorf("a free start should work with no uses left")
	}
}

// shapePack writes the Wild Shape fixture out as a content pack.
func shapePack(t *testing.T) PackSource {
	t.Helper()
	fl := shapeLib()
	files := map[string]string{}
	add := func(path string, v any) {
		b, err := json.Marshal(v)
		if err != nil {
			t.Fatal(err)
		}
		files[path] = string(b)
	}
	for id, f := range fl.features {
		add("features/"+id+".json", f)
	}
	for id, cl := range fl.classes {
		add("classes/"+id+".json", cl)
	}
	for id, cr := range fl.creatures {
		add("creatures/"+id+".json", cr)
	}
	add("skills.json", fl.Skills())
	return memPack("p", files)
}

func TestAPIWildShape(t *testing.T) {
	lib := mustLoad(t, LoadOptions{}, shapePack(t))
	if lib.HasErrors() {
		dumpIssues(t, lib)
		t.Fatal("the Wild Shape pack should load")
	}
	srv, store := newTestServer(t, func(cfg *Config) { cfg.Library = lib })
	c := druidChar(4, "wolf", "shell", "bear")
	c.ID = "d1"
	saveFixture(t, store, c)
	path := "/api/characters/d1/forms"

	wantError(t, call(t, srv, http.MethodPost, path, `{"start":{"id":"wild_shape","creature_id":"bear"}}`), http.StatusBadRequest, "bad_request")
	wantError(t, call(t, srv, http.MethodPost, path, `{"start":{"id":"wild_shape"}}`), http.StatusBadRequest, "bad_request")
	e := post(t, srv, path, `{"start":{"id":"wild_shape","creature_id":"wolf"}}`)
	if e.Sheet.Shape == nil || e.Sheet.Shape.CreatureID != "wolf" {
		t.Fatalf("shape after start: %+v", e.Sheet.Shape)
	}
	e = post(t, srv, path, `{"start":{"id":"wild_shape","creature_id":"shell"}}`)
	if e.Sheet.Shape == nil || e.Sheet.Shape.CreatureID != "shell" {
		t.Errorf("shape after change: %+v", e.Sheet.Shape)
	}
}
