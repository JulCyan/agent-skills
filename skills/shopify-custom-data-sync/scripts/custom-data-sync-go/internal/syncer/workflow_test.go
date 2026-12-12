package syncer

import (
	"bytes"
	"context"
	"encoding/json"
	"maps"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
)

func testRun(t *testing.T, p Plan) *RunStore {
	t.Helper()
	dir, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	run, err := CreateRun(filepath.Join(dir, "run"), p)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := run.Close(); err != nil {
			t.Error(err)
		}
	})
	return run
}
func executePlan(t *testing.T, p Plan, a Adapter) (*RunStore, Receipt) {
	t.Helper()
	run := testRun(t, p)
	if _, err := Apply(t.Context(), run, a, false, ""); err != nil {
		t.Fatal(err)
	}
	if _, err := Apply(t.Context(), run, a, true, p.SHA); err != nil {
		t.Fatal(err)
	}
	_, receipt, err := run.Load()
	if err != nil {
		t.Fatal(err)
	}
	return run, receipt
}
func TestCreateObjectDependencyAndRecovery(t *testing.T) {
	cfg, in, f := mixedFixture(t)
	cfg.Stores = cfg.Stores[:1]
	s := cfg.Stores[0]
	r := Resource{Kind: "metaobject", Type: "faq", Handle: "shipping"}
	before := f.states[resourceKey(s, r)]
	before.Exists = false
	before.ID = ""
	before.Fields = map[string]Field{}
	before.Definition.Publishable = true
	f.states[resourceKey(s, r)] = before
	in.Metafields[0].Type = "metaobject_reference"
	in.Metafields[0].Value = json.RawMessage(`{"ref":"faq"}`)
	mfr := Resource{Kind: "metafield", OwnerID: "gid://shopify/Product/1", OwnerKind: "product", Namespace: "custom", Key: "care"}
	f.states[resourceKey(s, mfr)] = Snapshot{Fields: map[string]Field{}, Definition: &Definition{ID: "gid://shopify/MetafieldDefinition/1", Fields: map[string]DefinitionField{"value": {Type: "metaobject_reference", Validations: []Validation{{Name: "metaobject_definition_id", Value: before.Definition.ID}}}}}}
	o := opts()
	o.OnMissing = "create"
	p, err := BuildPlan(t.Context(), cfg, in, f, o)
	if err != nil || len(p.Blockers) > 0 || p.Operations[0].Resource.Kind != "metaobject" {
		t.Fatalf("DAG plan %v %+v", err, p.Blockers)
	}

	t.Run("different mutation and observed IDs", func(t *testing.T) {
		var fork fakeAdapter
		fork.states = maps.Clone(f.states)
		fork.states[resourceKey(s, r)] = Snapshot{Fields: map[string]Field{}, Definition: before.Definition}
		fork.mutationID = "gid://shopify/Metaobject/99"
		run := testRun(t, p)
		if _, err := Apply(t.Context(), run, &fork, false, ""); err != nil {
			t.Fatal(err)
		}
		result, err := Apply(t.Context(), run, &fork, true, p.SHA)
		if err == nil || result.Status != "PARTIAL" || fork.writes != 1 || result.Outcomes["store-a/faq"].Status != "FAILED" {
			t.Fatalf("unexpected status %s or write count %d", result.Status, fork.writes)
		}
		_, receipt, err := run.Load()
		if err != nil {
			t.Fatal(err)
		}
		next, err := Recovery(t.Context(), p, receipt, &fork, false)
		if err != nil || len(next.Blockers) == 0 {
			t.Fatal("recovery accepted wrong ID")
		}
		var out bytes.Buffer
		args := []string{"readback", "--plan", filepath.Join(run.Dir, "plan.json")}
		if code := RunCLI(t.Context(), args, &out, ioDiscard{}, &fork); code != 1 || !strings.Contains(out.String(), `"store-a/faq":"MISMATCH"`) {
			t.Fatalf("wrong ID on readback %d %s", code, out.String())
		}
	})
	_, receipt := executePlan(t, p, f)
	if f.states[resourceKey(s, mfr)].Fields["value"].Value != "gid://shopify/Metaobject/2" || f.states[resourceKey(s, r)].Status != "DRAFT" {
		t.Fatal("dependency ID/DRAFT not bound")
	}
	observed, err := Readback(t.Context(), p, receipt, f)
	if err != nil || observed.Status != "OBSERVED_MATCH" {
		t.Fatal(err)
	}
	restored, err := Recovery(t.Context(), p, receipt, f, true)
	if err != nil || len(restored.Blockers) == 0 {
		t.Fatal("creation was automatically rolled back")
	}
	// A later reconcile observes the desired state, but never upgrades old evidence.
	for id, outcome := range receipt.Operations {
		outcome.Status = "UNKNOWN"
		receipt.Operations[id] = outcome
	}
	receipt.HasUnknown = true
	reconciled, err := Recovery(t.Context(), p, receipt, f, false)
	if err != nil || len(reconciled.Blockers) > 0 {
		t.Fatalf("reconcile %v %+v", err, reconciled.Blockers)
	}
	for _, op := range reconciled.Operations {
		if op.Action != "noop" {
			t.Fatal("observed desired should be noop")
		}
	}
	if !receipt.HasUnknown {
		t.Fatal("old receipt mutated")
	}
}
func TestRestoreAndReconcileRespectLaterChanges(t *testing.T) {
	p, run, f := savedPlan(t)
	if _, err := Apply(t.Context(), run, f, false, ""); err != nil {
		t.Fatal(err)
	}
	if _, err := Apply(t.Context(), run, f, true, p.SHA); err != nil {
		t.Fatal(err)
	}
	_, receipt, err := run.Load()
	if err != nil {
		t.Fatal(err)
	}
	restored, err := Recovery(t.Context(), p, receipt, f, true)
	if err != nil || len(restored.Blockers) > 0 {
		t.Fatalf("restore %v %+v", err, restored.Blockers)
	}
	_, _ = executePlan(t, restored, f)
	for _, op := range p.Operations {
		current, _ := f.Read(t.Context(), fakeConfig().Stores[0], op.Resource)
		if op.StoreID == "store-a" {
			for key := range op.Desired {
				if current.Fields[key].Value != op.Before.Fields[key].Value {
					t.Fatal("restore changed wrong value")
				}
			}
		}
	}
	// Restoring moved the selected value away from the old verified result.
	reconciled, err := Recovery(t.Context(), p, receipt, f, false)
	if err != nil || len(reconciled.Blockers) == 0 {
		t.Fatal("verified later edit was overwritten")
	}
}
func TestRestoreRejectsUnknownAndInvalidReferenceConstraints(t *testing.T) {
	cfg, in, f := mixedFixture(t)
	cfg.Stores = cfg.Stores[:1]
	in.Metaobjects = nil
	r := Resource{Kind: "metafield", OwnerID: "gid://shopify/Product/1", OwnerKind: "product", Namespace: "custom", Key: "care"}
	before := f.states[resourceKey(cfg.Stores[0], r)]
	before.Fields["value"] = Field{Type: "list.metaobject_reference", Value: `["gid://shopify/Metaobject/1"]`, Digest: "before"}
	before.Definition = &Definition{ID: "gid://shopify/MetafieldDefinition/1", Fields: map[string]DefinitionField{"value": {Type: "list.metaobject_reference", Validations: []Validation{{Name: "list.min", Value: "2"}}}}}
	f.states[resourceKey(cfg.Stores[0], r)] = before
	in.Metafields[0].Type = "list.metaobject_reference"
	in.Metafields[0].Value = json.RawMessage(`[{"kind":"metaobject","gid":"gid://shopify/Metaobject/1","store":"store-a"},{"kind":"metaobject","gid":"gid://shopify/Metaobject/2","store":"store-a"}]`)
	p, err := BuildPlan(t.Context(), cfg, in, f, opts())
	if err != nil || len(p.Blockers) > 0 {
		t.Fatalf("plan %v %+v", err, p.Blockers)
	}
	_, receipt := executePlan(t, p, f)
	restored, err := Recovery(t.Context(), p, receipt, f, true)
	if err != nil || len(restored.Blockers) == 0 {
		t.Fatal("restore ignored list.min")
	}
	// The run-level unknown marker remains authoritative even with verified items.
	_, plain, f2 := mixedFixture(t)
	p2, err := BuildPlan(t.Context(), fakeConfig(), plain, f2, opts())
	if err != nil {
		t.Fatal(err)
	}
	_, r2 := executePlan(t, p2, f2)
	r2.HasUnknown = true
	restored, err = Recovery(t.Context(), p2, r2, f2, true)
	if err != nil || len(restored.Blockers) == 0 {
		t.Fatal("restore ignored unknown evidence")
	}
}
func TestReferenceCyclesMissingAndKindChangesBlock(t *testing.T) {
	for _, mode := range []string{"cycle", "missing", "wrong-kind", "wrong-store", "definition"} {
		t.Run(mode, func(t *testing.T) {
			cfg, in, f := mixedFixture(t)
			cfg.Stores = cfg.Stores[:1]
			in.Metafields = nil
			r := Resource{Kind: "metaobject", Type: "faq", Handle: "shipping"}
			before := f.states[resourceKey(cfg.Stores[0], r)]
			before.Fields["answer"] = Field{Type: "metaobject_reference", Value: "gid://shopify/Metaobject/1"}
			before.Definition.Fields["answer"] = DefinitionField{Type: "metaobject_reference"}
			f.states[resourceKey(cfg.Stores[0], r)] = before
			raw := `{"ref":"faq"}`
			switch mode {
			case "missing":
				raw = `{"ref":"absent"}`
			case "wrong-kind":
				raw = `{"kind":"metaobject","byStore":{"store-a":{"kind":"page","handle":"mug"}}}`
			case "wrong-store":
				raw = `{"kind":"metaobject","gid":"gid://shopify/Metaobject/1","store":"store-b"}`
			case "definition":
				raw = `{"kind":"metaobject","type":"faq","handle":"other"}`
				before.Definition.Fields["answer"] = DefinitionField{Type: "metaobject_reference", Validations: []Validation{{Name: "metaobject_definition_id", Value: "gid://shopify/MetaobjectDefinition/2"}}}
			}
			in.Metaobjects[0].Fields["answer"] = InputValue{Type: "metaobject_reference", Value: json.RawMessage(raw)}
			p, err := BuildPlan(t.Context(), cfg, in, f, opts())
			if err != nil || len(p.Blockers) == 0 || f.writes != 0 {
				t.Fatalf("not blocked %v %+v", err, p)
			}
			run := testRun(t, p)
			if _, err = Apply(t.Context(), run, f, false, ""); err == nil {
				t.Fatal("blocked plan previewed")
			}
		})
	}
}
func TestSourceCopyFrozenAndSourceReferenceRemapped(t *testing.T) {
	cfg, in, f := mixedFixture(t)
	in.Metaobjects = nil
	r := Resource{Kind: "metafield", OwnerID: "gid://shopify/Product/1", OwnerKind: "product", Namespace: "custom", Key: "source"}
	f.states[resourceKey(cfg.Stores[0], r)] = Snapshot{Exists: true, Fields: map[string]Field{"value": {Type: "single_line_text_field", Value: "Frozen source"}}}
	in.Metafields[0].Value = nil
	in.Metafields[0].From = &Source{Store: "store-a", Owner: Locator{Kind: "product", Handle: "mug"}, Namespace: "custom", Key: "source"}
	p, err := BuildPlan(t.Context(), cfg, in, f, opts())
	if err != nil || len(p.Blockers) > 0 || len(p.Sources) != 1 {
		t.Fatalf("source not frozen once %v %+v", err, p)
	}
	f.states[resourceKey(cfg.Stores[0], r)] = Snapshot{Exists: true, Fields: map[string]Field{"value": {Type: "single_line_text_field", Value: "Later source"}}}
	_, receipt := executePlan(t, p, f)
	for _, op := range p.Operations {
		if receipt.Operations[op.ID].After.Fields["value"].Value != "Frozen source" {
			t.Fatal("source reread during execute")
		}
	}
	if p.Sources[0].Identity.Domain != "example-a.myshopify.com" {
		t.Fatal("source identity missing")
	}
}
func TestEvidenceAndPathFailuresNeverReplay(t *testing.T) {
	for _, mode := range []string{"intent-save", "accepted-save", "stale-lock", "symlink", "tamper", "private"} {
		t.Run(mode, func(t *testing.T) {
			cfg, in, f := mixedFixture(t)
			cfg.Stores = cfg.Stores[:1]
			p, err := BuildPlan(t.Context(), cfg, in, f, opts())
			if err != nil {
				t.Fatal(err)
			}
			run := testRun(t, p)
			if _, err = Apply(t.Context(), run, f, false, ""); err != nil {
				t.Fatal(err)
			}
			switch mode {
			case "intent-save":
				if err = os.Chmod(filepath.Join(run.Dir, "attempts.jsonl"), 0644); err != nil {
					t.Fatal(err)
				}
			case "accepted-save":
				f.hook = func(Operation) {
					if err := os.Chmod(filepath.Join(run.Dir, "attempts.jsonl"), 0644); err != nil {
						t.Error(err)
					}
				}
			case "stale-lock":
				if err = run.acquire(); err != nil {
					t.Fatal(err)
				}
			case "symlink":
				if err = os.Rename(filepath.Join(run.Dir, "receipt.json"), filepath.Join(run.Dir, "original.json")); err != nil {
					t.Fatal(err)
				}
				if err = os.Symlink("original.json", filepath.Join(run.Dir, "receipt.json")); err != nil {
					t.Fatal(err)
				}
			case "tamper":
				data, err := os.ReadFile(filepath.Join(run.Dir, "plan.json"))
				if err != nil {
					t.Fatal(err)
				}
				data = bytes.Replace(data, []byte("Hand wash"), []byte("Machine wash"), 1)
				if err = os.WriteFile(filepath.Join(run.Dir, "plan.json"), data, 0600); err != nil {
					t.Fatal(err)
				}
			case "private":
				if err = os.Chmod(filepath.Join(run.Dir, "receipt.json"), 0644); err != nil {
					t.Fatal(err)
				}
			}
			result, err := Apply(t.Context(), run, f, true, p.SHA)
			if err == nil {
				t.Fatal("fault did not fail")
			}
			want := 0
			if mode == "accepted-save" {
				want = 1
				if !result.HasUnknown || result.Status != "NEEDS_ATTENTION" {
					t.Fatalf("lost persistence uncertainty: %+v", result)
				}
			}
			if f.writes != want {
				t.Fatalf("writes=%d want=%d", f.writes, want)
			}
			if _, err = Apply(t.Context(), run, f, true, p.SHA); err == nil || f.writes != want {
				t.Fatal("fault allowed replay")
			}
		})
	}
}

type identityDrift struct{ *fakeAdapter }

func (f identityDrift) Identity(ctx context.Context, s Store) (Identity, error) {
	i, err := f.fakeAdapter.Identity(ctx, s)
	i.AppID = "gid://shopify/App/2"
	return i, err
}
func TestHashIdentityScopeAndCLI(t *testing.T) {
	p, run, f := savedPlan(t)
	if _, err := Apply(t.Context(), run, f, true, p.SHA); err == nil {
		t.Fatal("execute without preview")
	}
	if _, err := Apply(t.Context(), run, f, false, ""); err != nil {
		t.Fatal(err)
	}
	if _, err := Apply(t.Context(), run, f, true, strings.Repeat("0", 64)); err == nil {
		t.Fatal("wrong hash")
	}
	if _, err := Apply(t.Context(), run, identityDrift{f}, true, p.SHA); err == nil || f.writes != 0 {
		t.Fatal("identity drift allowed")
	}
	for _, args := range [][]string{{"apply", "--plan", filepath.Join(run.Dir, "plan.json"), "--stores", "all"}, {"plan", "--reconcile", filepath.Join(run.Dir, "plan.json"), "--stores", "all", "--out", "unused"}} {
		var out bytes.Buffer
		if code := RunCLI(t.Context(), args, &out, ioDiscard{}, f); code != 2 {
			t.Fatalf("scope widening code=%d %s", code, out.String())
		}
	}
	var out bytes.Buffer
	if code := RunCLI(t.Context(), []string{"inspect", "--plan", filepath.Join(run.Dir, "plan.json")}, &out, ioDiscard{}, nil); code != 0 {
		t.Fatalf("offline inspect %d %s", code, out.String())
	}
}

type ioDiscard struct{}

func (ioDiscard) Write(b []byte) (int, error) { return len(b), nil }

func TestAcceptedMismatchAndMetaobjectRaceAreNotCAS(t *testing.T) {
	cfg, in, f := mixedFixture(t)
	cfg.Stores = cfg.Stores[:1]
	in.Metafields = nil
	p, err := BuildPlan(t.Context(), cfg, in, f, opts())
	if err != nil {
		t.Fatal(err)
	}
	run := testRun(t, p)
	if _, err = Apply(t.Context(), run, f, false, ""); err != nil {
		t.Fatal(err)
	}
	// Simulate a concurrent writer changing an unselected field between the
	// immediate prewrite read and the upsert. Readback detects, but cannot prevent it.
	f.hook = func(op Operation) {
		state := f.states[resourceKey(cfg.Stores[0], op.Resource)]
		state.Fields["note"] = Field{Type: "single_line_text_field", Value: "Concurrent edit"}
	}
	result, err := Apply(t.Context(), run, f, true, p.SHA)
	if err == nil || result.Status != "PARTIAL" || p.Operations[0].Guard != "read-check-readback" {
		t.Fatalf("race mislabeled %+v %v", result, err)
	}
	_, receipt, err := run.Load()
	if err != nil {
		t.Fatal(err)
	}
	if !receipt.Operations[p.Operations[0].ID].WriteAccepted {
		t.Fatal("accepted evidence lost")
	}
}

type parallelAdapter struct {
	*fakeAdapter
	first, second chan struct{}
	once1, once2  sync.Once
}

func (a *parallelAdapter) Write(ctx context.Context, s Store, op Operation, fields map[string]Field) (string, error) {
	if s.ID == "store-a" {
		a.once1.Do(func() { close(a.first) })
		<-a.second
		return "", &WriteError{Message: "synthetic rejected write"}
	}
	a.once2.Do(func() { close(a.second) })
	<-a.first
	return a.fakeAdapter.Write(ctx, s, op, fields)
}
func TestParallelCollectsInflightAndStopsNewTasks(t *testing.T) {
	cfg, in, f := mixedFixture(t)
	p, err := BuildPlan(t.Context(), cfg, in, f, opts())
	if err != nil {
		t.Fatal(err)
	}
	a := &parallelAdapter{fakeAdapter: f, first: make(chan struct{}), second: make(chan struct{})}
	run := testRun(t, p)
	if _, err = Apply(t.Context(), run, a, false, ""); err != nil {
		t.Fatal(err)
	}
	result, err := Apply(t.Context(), run, a, true, p.SHA)
	if err == nil || result.Status != "PARTIAL" || result.Counts["VERIFIED"] < 1 || result.Counts["FAILED"] != 1 {
		t.Fatalf("in-flight results lost %+v %v", result, err)
	}
}

func TestReadbackRejectsIncompletePlans(t *testing.T) {
	cfg, in, f := mixedFixture(t)
	cfg.Stores = cfg.Stores[:1]
	in.Metafields[0].Value = json.RawMessage(`"Old care"`)
	delete(f.states, resourceKey(cfg.Stores[0], Resource{Kind: "metaobject", Type: "faq", Handle: "shipping"}))
	for _, failAll := range []bool{true, false} {
		f.readFailure = failAll
		p, err := BuildPlan(t.Context(), cfg, in, f, opts())
		if err != nil || len(p.Blockers) == 0 {
			t.Fatalf("expected blocked plan: %v", err)
		}
		run := testRun(t, p)
		f.readFailure = false
		var out bytes.Buffer
		code := RunCLI(t.Context(), []string{"readback", "--plan", filepath.Join(run.Dir, "plan.json")}, &out, ioDiscard{}, f)
		if code != 3 || !strings.Contains(out.String(), `"status":"BLOCKED"`) || !strings.Contains(out.String(), "store-a/faq") || strings.Contains(out.String(), "reconcile") {
			t.Errorf("incomplete plan: %d %s", code, out.String())
		}
	}
}
