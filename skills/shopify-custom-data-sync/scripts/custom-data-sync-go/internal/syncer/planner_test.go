package syncer

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"sync"
	"testing"
)

type fakeAdapter struct {
	mu           sync.Mutex
	states       map[string]Snapshot
	writes       int
	readFailure  bool
	writeFailure bool
	unknown      bool
	mismatch     bool
	mutationID   string
	hook         func(Operation)
}

func fakeConfig() Config {
	return Config{SchemaVersion: 1, Stores: []Store{{ID: "store-a", ShopifyStore: "example-a", Enabled: true, APIVersion: APIVersion, Auth: Auth{AccessTokenEnv: "SYNTHETIC_TOKEN_A"}}, {ID: "store-b", ShopifyStore: "example-b", Enabled: true, APIVersion: APIVersion, Auth: Auth{AccessTokenEnv: "SYNTHETIC_TOKEN_B"}}}}
}
func (f *fakeAdapter) Identity(_ context.Context, s Store) (Identity, error) {
	return Identity{ShopID: "gid://shopify/Shop/1", Domain: s.ShopifyStore + ".myshopify.com", AppID: "gid://shopify/App/1", InstallationID: "gid://shopify/AppInstallation/1", Scopes: []string{"read_content", "read_metaobjects", "read_products", "write_content", "write_metaobjects", "write_products"}}, nil
}
func (f *fakeAdapter) Resolve(_ context.Context, s Store, l Locator) (Resolved, error) {
	l, err := locatorFor(l, s.ID)
	if err != nil {
		return Resolved{}, err
	}
	id := l.GID
	if id == "" {
		switch l.Kind {
		case "shop":
			id = "gid://shopify/Shop/1"
		case "product":
			id = "gid://shopify/Product/1"
		case "metaobject":
			id = "gid://shopify/Metaobject/1"
		default:
			return Resolved{}, fmt.Errorf("not found")
		}
	}
	return Resolved{ID: id, Kind: l.Kind, Handle: l.Handle, Type: l.Type, DefinitionID: "gid://shopify/MetaobjectDefinition/1"}, nil
}
func resourceKey(s Store, r Resource) string { return s.ID + ":" + hash(r) }
func (f *fakeAdapter) Read(_ context.Context, s Store, r Resource) (Snapshot, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.readFailure {
		return Snapshot{}, fmt.Errorf("synthetic read failure")
	}
	v, ok := f.states[resourceKey(s, r)]
	if !ok {
		return Snapshot{}, fmt.Errorf("fixture resource missing")
	}
	raw, err := json.Marshal(v)
	if err != nil {
		return Snapshot{}, err
	}
	var copy Snapshot
	err = Decode(raw, &copy)
	return copy, err
}
func (f *fakeAdapter) Write(_ context.Context, s Store, op Operation, fields map[string]Field) (string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.writes++
	if f.writeFailure {
		return "", &WriteError{Unknown: f.unknown, Message: "synthetic write failure"}
	}
	state := f.states[resourceKey(s, op.Resource)]
	if f.hook != nil {
		f.hook(op)
	}
	if state.Fields == nil {
		state.Fields = map[string]Field{}
	}
	for key, value := range fields {
		value.Digest = "digest-after"
		state.Fields[key] = value
	}
	if !state.Exists {
		state.Exists = true
		if op.Resource.Kind == "metaobject" {
			state.ID = "gid://shopify/Metaobject/2"
			if state.Definition.Publishable {
				state.Status = "DRAFT"
			}
		} else {
			state.ID = "gid://shopify/Metafield/2"
		}
	}
	if f.mismatch {
		state.Fields["value"] = Field{Type: "single_line_text_field", Value: "wrong"}
	}
	f.states[resourceKey(s, op.Resource)] = state
	if f.mutationID != "" {
		return f.mutationID, nil
	}
	return state.ID, nil
}
func mixedFixture(t *testing.T) (Config, Input, *fakeAdapter) {
	t.Helper()
	cfg := fakeConfig()
	var in Input
	if err := Decode([]byte(`{"schemaVersion":1,"metafields":[{"id":"care","owner":{"kind":"product","handle":"mug"},"namespace":"custom","key":"care","type":"single_line_text_field","value":"Hand wash"}],"metaobjects":[{"id":"faq","type":"faq","handle":"shipping","fields":{"answer":{"type":"multi_line_text_field","value":"Two days"}}}]}`), &in); err != nil {
		t.Fatal(err)
	}
	f := &fakeAdapter{states: map[string]Snapshot{}}
	for _, s := range cfg.Stores {
		f.states[resourceKey(s, Resource{Kind: "metafield", OwnerID: "gid://shopify/Product/1", OwnerKind: "product", Namespace: "custom", Key: "care"})] = Snapshot{Exists: true, ID: "gid://shopify/Metafield/1", Fields: map[string]Field{"value": {Type: "single_line_text_field", Value: "Old care", Digest: "digest-before"}}}
		f.states[resourceKey(s, Resource{Kind: "metaobject", Type: "faq", Handle: "shipping"})] = Snapshot{Exists: true, ID: "gid://shopify/Metaobject/1", Fields: map[string]Field{"answer": {Type: "multi_line_text_field", Value: "Old answer"}, "note": {Type: "single_line_text_field", Value: "Keep me"}}, Definition: &Definition{ID: "gid://shopify/MetaobjectDefinition/1", Type: "faq", Fields: map[string]DefinitionField{"answer": {Type: "multi_line_text_field", Required: true}, "note": {Type: "single_line_text_field"}}}}
	}
	return cfg, in, f
}
func opts() PlanOptions { return PlanOptions{Stores: "all", OnMissing: "error", Parallel: 2} }
func TestMixedPlanAndRequireCAS(t *testing.T) {
	cfg, in, f := mixedFixture(t)
	p, err := BuildPlan(t.Context(), cfg, in, f, opts())
	if err != nil || len(p.Blockers) > 0 || len(p.Operations) != 4 {
		t.Fatalf("plan=%+v error=%v", p, err)
	}
	if f.writes != 0 {
		t.Fatal("plan wrote")
	}
	o := opts()
	o.RequireCAS = true
	p, err = BuildPlan(t.Context(), cfg, in, f, o)
	if err != nil || len(p.Blockers) == 0 {
		t.Fatalf("CAS policy not enforced: %v", err)
	}
}
func TestPlanAllTargetsBeforeAnyWrite(t *testing.T) {
	cfg, in, f := mixedFixture(t)
	f.readFailure = true
	p, err := BuildPlan(t.Context(), cfg, in, f, opts())
	if err != nil || len(p.Blockers) == 0 || f.writes != 0 {
		t.Fatalf("missing global preflight: %v", err)
	}
}
func TestRecipeOnlyChangesSelectedFilename(t *testing.T) {
	field := RecipeField{VersionPattern: `^4\.\d+\.\d+$`, FilenamePattern: `^App-(?P<version>4\.\d+\.\d+)\.exe$`}
	got, err := replaceVersion("https://cdn.example.com/4.1.0/App-4.1.0.exe?q=4.1.0#4.1.0", field, "4.2.0")
	if err != nil || got != "https://cdn.example.com/4.1.0/App-4.2.0.exe?q=4.1.0#4.1.0" {
		t.Fatalf("got %s %v", got, err)
	}
}

func TestAllIsReserved(t *testing.T) {
	cfg := fakeConfig()
	cfg.Stores[0].ID = "all"
	if _, err := SelectStores(cfg, "all"); err == nil {
		t.Fatal("ambiguous store selector accepted")
	}
}

func TestOnlySelectedSourceFieldsAreSaved(t *testing.T) {
	cfg, in, f := mixedFixture(t)
	in.Metafields = nil
	m := &in.Metaobjects[0]
	m.From = &Source{Store: "store-a", Type: m.Type, Handle: m.Handle}
	m.Fields = nil
	m.FieldKeys = []string{"answer"}
	o := opts()
	o.Stores = "store-b"
	r := Resource{Kind: "metaobject", Type: m.Type, Handle: m.Handle}
	source := f.states[resourceKey(cfg.Stores[0], r)]
	source.Fields["note"] = Field{Type: "single_line_text_field", Value: "unselected-source-note"}
	p, err := BuildPlan(t.Context(), cfg, in, f, o)
	if err != nil || len(p.Blockers) > 0 || len(p.Sources) != 1 {
		t.Fatalf("copy: %v %v", err, p.Blockers)
	}
	raw, err := json.Marshal(p)
	if err != nil || bytes.Contains(raw, []byte("unselected-source-note")) || len(p.Sources[0].Snapshot.Fields) != 1 || p.Sources[0].Snapshot.Fields["answer"].Value != "Old answer" {
		t.Fatal("source evidence must contain only selected values")
	}
	if p.Operations[0].Before.Fields["note"].Value != "Keep me" {
		t.Fatal("target drift protection lost")
	}

	// Another entry can use a different selection from the same source.
	second := *m
	second.ID, second.Handle, second.FieldKeys = "returns", "returns", []string{"note"}
	in.Metaobjects = append(in.Metaobjects, second)
	target := f.states[resourceKey(cfg.Stores[1], r)]
	r.Handle = second.Handle
	target.ID = "gid://shopify/Metaobject/3"
	f.states[resourceKey(cfg.Stores[1], r)] = target
	p, err = BuildPlan(t.Context(), cfg, in, f, o)
	if err != nil || len(p.Blockers) > 0 || len(p.Sources) != 1 || len(p.Sources[0].Snapshot.Fields) != 2 {
		t.Fatalf("shared source: %v %v", err, p.Blockers)
	}
}
