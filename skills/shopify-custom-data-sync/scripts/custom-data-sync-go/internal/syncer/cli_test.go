package syncer

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

type modeProbe struct {
	*fakeAdapter
	identities int
}

func (a *modeProbe) Identity(ctx context.Context, s Store) (Identity, error) {
	a.identities++
	return a.fakeAdapter.Identity(ctx, s)
}

func TestCLIRejectsAmbiguousModesBeforeIO(t *testing.T) {
	_, run, fake := savedPlan(t)
	parent := filepath.Join(run.Dir, "plan.json")
	examples := filepath.Join("..", "..", "..", "..", "assets", "examples")
	plan := []string{"plan", "--stores-config", filepath.Join(examples, "stores.json"),
		"--input", filepath.Join(examples, "desired.json"), "--stores", "store-a"}
	for _, tc := range []struct {
		name string
		args []string
		want string
	}{
		{"empty snapshot", append(plan, "--snapshot", ""), "--snapshot"},
		{"blank snapshot", append(plan, "--snapshot= \t"), "--snapshot"},
		{"empty readback snapshot", []string{"readback", "--plan", parent, "--snapshot="}, "--snapshot"},
		{"repeated snapshot", append(plan, "--snapshot", "hidden.json", "--snapshot", "other.json"), "--snapshot"},
		{"replaced empty snapshot", append(plan, "--snapshot=", "--snapshot", "hidden.json"), "--snapshot"},
		{"empty reconcile", append(plan, "--reconcile="), "--reconcile"},
		{"empty restore", append(plan, "--restore-from", ""), "--restore-from"},
		{"blank restore", []string{"plan", "--restore-from=  "}, "--restore-from"},
		{"repeated reconcile", []string{"plan", "--reconcile", "hidden.json", "--reconcile", parent}, "--reconcile"},
		{"repeated restore", []string{"plan", "--restore-from", run.Dir, "--restore-from", run.Dir}, "--restore-from"},
		{"mixed recovery", []string{"plan", "--reconcile", parent, "--restore-from", run.Dir}, "recovery"},
		{"recovery with snapshot", []string{"plan", "--snapshot", "hidden.json", "--reconcile", parent}, "recovery"},
		{"recovery with override", []string{"plan", "--restore-from", run.Dir, "--stores", "all"}, "recovery"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			outDir := filepath.Join(filepath.Dir(run.Dir), tc.name)
			args := tc.args
			if args[0] == "plan" {
				args = append(args, "--out", outDir)
			}
			probe := &modeProbe{fakeAdapter: fake}
			var out bytes.Buffer
			code := RunCLI(t.Context(), args, &out, ioDiscard{}, probe)
			var result Result
			if err := json.Unmarshal(out.Bytes(), &result); err != nil {
				t.Fatal(err)
			}
			if probe.identities != 0 || probe.writes != 0 || code != 2 || result.Status != "USAGE_ERROR" {
				t.Fatalf("exit=%d status=%s identities=%d writes=%d", code, result.Status, probe.identities, probe.writes)
			}
			if !strings.Contains(result.Error, tc.want) || strings.Contains(out.String(), "hidden.json") ||
				strings.Contains(out.String(), run.Dir) {
				t.Fatal("expected an actionable error without input paths")
			}
			if _, err := os.Stat(outDir); !errors.Is(err, os.ErrNotExist) {
				t.Fatal("invalid arguments must not create a run")
			}
		})
	}
}

func TestCLIRecoveryModeWithoutSnapshot(t *testing.T) {
	_, run, fake := savedPlan(t)
	probe := &modeProbe{fakeAdapter: fake}
	outDir := filepath.Join(filepath.Dir(run.Dir), "new plan")
	args := []string{"plan", "--reconcile", filepath.Join(run.Dir, "plan.json"), "--out", outDir, "--format", "text"}
	var out bytes.Buffer
	code := RunCLI(t.Context(), args, &out, ioDiscard{}, probe)
	if code != 0 || !strings.Contains(out.String(), "PLANNED") || probe.identities == 0 || probe.writes != 0 {
		t.Fatalf("expected a read-only recovery plan, exit=%d identities=%d writes=%d", code, probe.identities, probe.writes)
	}
}
