package syncer

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestSourceVariantRequiresExplicitTargetMapping(t *testing.T) {
	for _, mapped := range []bool{false, true} {
		t.Run(map[bool]string{false: "unmapped", true: "mapped"}[mapped], func(t *testing.T) {
			cfg, in, f := mixedFixture(t)
			in.Metaobjects = nil
			sourceResource := Resource{Kind: "metafield", OwnerID: "gid://shopify/Product/1", OwnerKind: "product", Namespace: "custom", Key: "source"}
			f.states[resourceKey(cfg.Stores[0], sourceResource)] = Snapshot{Exists: true, Fields: map[string]Field{"value": {Type: "variant_reference", Value: "gid://shopify/ProductVariant/1"}}}
			targetResource := sourceResource
			targetResource.Key = "care"
			before := f.states[resourceKey(cfg.Stores[1], targetResource)]
			before.Fields["value"] = Field{Type: "variant_reference", Value: "gid://shopify/ProductVariant/2", Digest: "before"}
			f.states[resourceKey(cfg.Stores[1], targetResource)] = before
			in.Metafields[0].Type = "variant_reference"
			in.Metafields[0].Value = nil
			in.Metafields[0].From = &Source{Store: "store-a", Owner: Locator{Kind: "product", Handle: "mug"}, Namespace: "custom", Key: "source"}
			if mapped {
				in.ReferenceMap = map[string]Locator{"gid://shopify/ProductVariant/1": {Kind: "variant", ByStore: map[string]Locator{"store-b": {GID: "gid://shopify/ProductVariant/11", Store: "store-b"}}}}
			}
			o := opts()
			o.Stores = "store-b"
			p, err := BuildPlan(t.Context(), cfg, in, f, o)
			if err != nil {
				t.Fatal(err)
			}
			if !mapped {
				if len(p.Blockers) == 0 {
					t.Fatal("source GID reused across stores")
				}
				return
			}
			if len(p.Blockers) > 0 || p.Operations[0].References["value"][0].Resolved.ID != "gid://shopify/ProductVariant/11" {
				t.Fatalf("target mapping failed %+v", p.Blockers)
			}
			_, _ = executePlan(t, p, f)
		})
	}
}
func TestRecipeChannelPlatformAndVersionContracts(t *testing.T) {
	cfg := fakeConfig()
	f := &fakeAdapter{states: map[string]Snapshot{}}
	in := Input{SchemaVersion: 1}
	for _, entry := range []struct{ channel, platform, version, extension string }{{"stable", "windows", "4.1.0", "exe"}, {"stable", "macos", "4.1.0", "dmg"}, {"preview", "windows", "2026.12", "zip"}} {
		field := RecipeField{ID: entry.channel + "-" + entry.platform, Channel: entry.channel, Platform: entry.platform, Owner: Locator{Kind: "shop"}, Namespace: "downloads", Key: entry.channel + "_" + entry.platform, Type: "url", VersionPattern: `\d+\.\d+\.\d+`, FilenamePattern: `^App-(?P<version>\d+\.\d+\.\d+)\.` + entry.extension + `$`}
		if entry.channel == "preview" {
			field.VersionPattern = `\d{4}\.\d{2}`
			field.FilenamePattern = `^App-(?P<version>\d{4}\.\d{2})\.zip$`
		}
		in.Recipe = append(in.Recipe, field)
		for _, s := range cfg.Stores {
			r := Resource{Kind: "metafield", OwnerKind: "shop", OwnerID: "gid://shopify/Shop/1", Namespace: field.Namespace, Key: field.Key}
			f.states[resourceKey(s, r)] = Snapshot{Exists: true, ID: fmt.Sprintf("gid://shopify/Metafield/%d", len(in.Recipe)), Fields: map[string]Field{"value": {Type: "url", Value: "https://cdn.example.com/4.1.0/App-" + entry.version + "." + entry.extension + "?v=4.1.0#4.1.0", Digest: "before"}}}
		}
	}
	o := opts()
	o.Recipe = "software-version"
	o.Channel = "stable"
	o.Platform = "windows"
	o.Version = "4.2.0"
	p, err := BuildPlan(t.Context(), cfg, in, f, o)
	if err != nil || len(p.Blockers) > 0 || len(p.Operations) != 2 {
		t.Fatalf("windows selection %v %+v", err, p.Blockers)
	}
	for _, op := range p.Operations {
		if op.Desired["value"].Value != "https://cdn.example.com/4.1.0/App-4.2.0.exe?v=4.1.0#4.1.0" {
			t.Fatal("recipe changed non-filename URL components")
		}
	}
	_, _ = executePlan(t, p, f)
	o.Channel = "preview"
	o.Version = "2026.13"
	p, err = BuildPlan(t.Context(), cfg, in, f, o)
	if err != nil || len(p.Blockers) > 0 || len(p.Operations) != 2 {
		t.Fatalf("custom version rule %v %+v", err, p.Blockers)
	}
	o.Version = "bad"
	p, err = BuildPlan(t.Context(), cfg, in, f, o)
	if err != nil || len(p.Blockers) == 0 {
		t.Fatal("bad version accepted")
	}
	o.Platform = "unknown"
	if _, err = BuildPlan(t.Context(), cfg, in, f, o); err == nil {
		t.Fatal("unknown platform accepted")
	}
}
func TestDefinitionMissingDuplicateAndNoop(t *testing.T) {
	for _, mode := range []string{"missing", "definition", "required", "duplicate", "noop"} {
		t.Run(mode, func(t *testing.T) {
			cfg, in, f := mixedFixture(t)
			cfg.Stores = cfg.Stores[:1]
			r := Resource{Kind: "metaobject", Type: "faq", Handle: "shipping"}
			state := f.states[resourceKey(cfg.Stores[0], r)]
			switch mode {
			case "missing":
				state.Exists = false
			case "definition":
				state.Definition = nil
			case "required":
				state.Exists = false
				state.Fields = map[string]Field{}
				state.Definition.Fields["extra"] = DefinitionField{Type: "url", Required: true}
			case "duplicate":
				extra := in.Metafields[0]
				extra.ID = "duplicate"
				in.Metafields = append(in.Metafields, extra)
			case "noop":
				in.Metafields = nil
				in.Metaobjects[0].Fields["answer"] = InputValue{Type: "multi_line_text_field", Value: json.RawMessage(`"Old answer"`)}
			}
			f.states[resourceKey(cfg.Stores[0], r)] = state
			o := opts()
			if mode == "required" {
				o.OnMissing = "create"
			}
			if mode == "noop" {
				o.RequireCAS = true
			}
			p, err := BuildPlan(t.Context(), cfg, in, f, o)
			if err != nil {
				t.Fatal(err)
			}
			if mode == "noop" {
				if len(p.Blockers) > 0 || p.Operations[0].Action != "noop" {
					t.Fatal("no-op unnecessarily blocked")
				}
				_, _ = executePlan(t, p, f)
				if f.writes != 0 {
					t.Fatal("noop wrote")
				}
			} else if len(p.Blockers) == 0 {
				t.Fatal("unsafe input not blocked")
			}
		})
	}
}
func TestColdStartIntentReadbackAndCancellation(t *testing.T) {
	p, run, f := savedPlan(t)
	_, receipt, err := run.Load()
	if err != nil {
		t.Fatal(err)
	}
	receipt.HasIntent = true
	receipt.Status = "EXECUTING"
	receipt.Operations[p.Operations[0].ID] = Outcome{Status: "WRITE_INTENT"}
	if err = run.Save(receipt, "synthetic-crash"); err != nil {
		t.Fatal(err)
	}
	fresh, err := OpenRun(filepath.Join(run.Dir, "plan.json"))
	if err != nil {
		t.Fatal(err)
	}
	defer fresh.Close()
	if _, err = Apply(t.Context(), fresh, f, true, p.SHA); err == nil || f.writes != 0 {
		t.Fatal("cold start replayed write intent")
	}
	if result, err := Readback(t.Context(), p, receipt, f); err == nil || result.Status != "MISMATCH" {
		t.Fatal("cold readback forged match")
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	var out bytes.Buffer
	if code := RunCLI(ctx, []string{"readback", "--plan", filepath.Join(run.Dir, "plan.json")}, &out, ioDiscard{}, f); code != 130 {
		t.Fatalf("cancellation code=%d %s", code, out.String())
	}
	// A symlinked directory cannot redirect evidence to another location.
	dir, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	alias := filepath.Join(dir, "alias")
	if err = os.Symlink(run.Dir, alias); err != nil {
		t.Fatal(err)
	}
	if _, err = OpenRun(filepath.Join(alias, "plan.json")); err == nil {
		t.Fatal("symlinked run allowed")
	}
}
func TestNumericWireCanonicalization(t *testing.T) {
	got, err := canonicalField(Field{Type: "list.number_decimal", Value: `["1.2500","2.00"]`})
	if err != nil || got.Value != `["1.25","2"]` {
		t.Fatalf("numeric wire %s %v", got.Value, err)
	}
	got, err = canonicalField(Field{Type: "json", Value: `{"n":1.0,"large":9007199254740993}`})
	if err != nil || !strings.Contains(got.Value, `"n":1`) || !strings.Contains(got.Value, "9007199254740993") {
		t.Fatalf("json precision %s %v", got.Value, err)
	}
}

func TestPageWriteScopeAlternatives(t *testing.T) {
	for _, scope := range []string{"write_content", "write_online_store_pages", "read_online_store_pages"} {
		op := Operation{Resource: Resource{Kind: "metafield", OwnerKind: "page"}, Before: Snapshot{Exists: true, Fields: map[string]Field{"value": {Type: "single_line_text_field", Value: "before", Digest: "digest"}}}, Desired: map[string]Field{"value": {Type: "single_line_text_field", Value: "after"}}}
		err := prepareOperation(&op, PlanOptions{OnMissing: "error"}, Identity{Scopes: []string{scope}})
		if (err != nil) != (scope == "read_online_store_pages") {
			t.Fatalf("scope %s: %v", scope, err)
		}
	}
}
