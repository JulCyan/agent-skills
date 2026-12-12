package syncer

import (
	"path/filepath"
	"testing"
)

func savedPlan(t *testing.T) (Plan, *RunStore, *fakeAdapter) {
	t.Helper()
	cfg, in, f := mixedFixture(t)
	p, err := BuildPlan(t.Context(), cfg, in, f, opts())
	if err != nil {
		t.Fatal(err)
	}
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
	return p, run, f
}
func TestPreviewExecuteReadbackAndReplay(t *testing.T) {
	p, run, f := savedPlan(t)
	result, err := Apply(t.Context(), run, f, false, "")
	if err != nil || result.Status != "PREVIEWED" || f.writes != 0 {
		t.Fatalf("preview %v %+v", err, result)
	}
	result, err = Apply(t.Context(), run, f, true, p.SHA)
	if err != nil || result.Status != "SUCCEEDED" || f.writes != 4 {
		t.Fatalf("execute %v %+v", err, result)
	}
	result, err = Readback(t.Context(), p, Receipt{Operations: result.Outcomes}, f)
	if err != nil || result.Status != "OBSERVED_MATCH" {
		t.Fatalf("readback %v %+v", err, result)
	}
	if _, err = Apply(t.Context(), run, f, true, p.SHA); err == nil || f.writes != 4 {
		t.Fatal("replayed intent")
	}
	for _, s := range f.states {
		if s.Definition != nil && s.Fields["note"].Value != "Keep me" {
			t.Fatal("unselected object field changed")
		}
	}
}
func TestUnknownWriteStopsAndCannotBeReplayed(t *testing.T) {
	p, run, f := savedPlan(t)
	if _, err := Apply(t.Context(), run, f, false, ""); err != nil {
		t.Fatal(err)
	}
	f.writeFailure = true
	f.unknown = true
	result, err := Apply(t.Context(), run, f, true, p.SHA)
	if err == nil || !result.HasUnknown {
		t.Fatalf("unknown lost: %+v %v", result, err)
	}
	writes := f.writes
	if _, err = Apply(t.Context(), run, f, true, p.SHA); err == nil || f.writes != writes {
		t.Fatal("unknown write replayed")
	}
}
func TestExecutionRechecksAllTargets(t *testing.T) {
	p, run, f := savedPlan(t)
	if _, err := Apply(t.Context(), run, f, false, ""); err != nil {
		t.Fatal(err)
	}
	f.readFailure = true
	if _, err := Apply(t.Context(), run, f, true, p.SHA); err == nil || f.writes != 0 {
		t.Fatal("preflight failure allowed writes")
	}
}
