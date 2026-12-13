package syncer

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
)

const Help = `custom-data-sync — Shopify Custom Data, API 2026-10

plan --stores-config FILE --input FILE --stores ID[,ID]|all --out NEW_DIR
     [--on-missing error|create] [--parallel 1..64] [--require-cas]
     [--snapshot FILE] [--recipe software-version --channel NAME --platform NAME[,NAME]|all --version VALUE]
plan --reconcile RUN/plan.json --out NEW_DIR
plan --restore-from RUN_OR_PLAN --out NEW_DIR
apply --plan RUN/plan.json                         (read-only preview)
apply --plan RUN/plan.json --execute --expect-plan SHA256
readback --plan RUN/plan.json [--snapshot FILE]    (independent observation)
inspect --plan RUN/plan.json                     (offline)
doctor --stores-config FILE --stores ID[,ID]|all  (environment presence only)

All commands support --format json|text (default json).
Use --snapshot, --reconcile or --restore-from at most once, with a non-blank path.
Exit: 0 success, 1 failed/mismatch, 2 usage/setup, 3 blocked/conflict,
      4 partial/unknown, 130 cancelled. No implicit remote mutation.
Tokens are read only from the configured process environment variable.
Snapshot plans cannot execute. Metaobjects use read-check-readback, not CAS.
`

// RunCLI has an injectable adapter; nil selects the production Shopify transport.
func RunCLI(ctx context.Context, args []string, out, diagnostics io.Writer, adapter Adapter) int {
	if len(args) == 0 || args[0] == "help" || args[0] == "--help" || args[0] == "-h" {
		fmt.Fprint(out, Help)
		return 0
	}
	command := args[0]
	f := flag.NewFlagSet(command, flag.ContinueOnError)
	f.SetOutput(io.Discard)
	format := f.String("format", "json", "")
	var configPath, inputPath, stores, output, snapshotPath, planPath, reconcile, restore, expected, recipe, channel, platform, version, onMissing string
	var parallel int
	var requireCAS, execute bool
	// Preserve explicit empty values as errors, even if a later flag replaces them.
	// Report them after parsing so --format still applies.
	var modeErr error
	modePath := func(name string, dst *string) {
		f.Func(name, "", func(value string) error {
			if *dst != "" || strings.TrimSpace(value) == "" {
				modeErr = fmt.Errorf("--%s requires a single non-blank path", name)
			}
			*dst = value
			return nil
		})
	}
	switch command {
	case "plan":
		f.StringVar(&configPath, "stores-config", "", "")
		f.StringVar(&inputPath, "input", "", "")
		f.StringVar(&stores, "stores", "", "")
		f.StringVar(&output, "out", "", "")
		modePath("snapshot", &snapshotPath)
		f.StringVar(&onMissing, "on-missing", "error", "")
		f.IntVar(&parallel, "parallel", 1, "")
		f.BoolVar(&requireCAS, "require-cas", false, "")
		f.StringVar(&recipe, "recipe", "", "")
		f.StringVar(&channel, "channel", "", "")
		f.StringVar(&platform, "platform", "", "")
		f.StringVar(&version, "version", "", "")
		modePath("reconcile", &reconcile)
		modePath("restore-from", &restore)
	case "apply":
		f.StringVar(&planPath, "plan", "", "")
		f.BoolVar(&execute, "execute", false, "")
		f.StringVar(&expected, "expect-plan", "", "")
	case "readback":
		f.StringVar(&planPath, "plan", "", "")
		modePath("snapshot", &snapshotPath)
	case "inspect":
		f.StringVar(&planPath, "plan", "", "")
	case "doctor":
		f.StringVar(&configPath, "stores-config", "", "")
		f.StringVar(&stores, "stores", "", "")
	default:
		return emitResult(out, "json", Result{SchemaVersion: 1, Command: command, Status: "USAGE_ERROR", Error: "unknown command"}, 2)
	}
	if err := f.Parse(args[1:]); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			fmt.Fprint(out, Help)
			return 0
		}
		return emitResult(out, "json", Result{SchemaVersion: 1, Command: command, Status: "USAGE_ERROR", Error: "unknown flag or invalid argument; use help"}, 2)
	}
	result := Result{SchemaVersion: 1, Command: command}
	finish := func(err error, code int) int {
		if err != nil {
			result.Error = err.Error()
		}
		if ctx.Err() != nil {
			result.Status = "CANCELLED"
			if result.HasUnknown {
				code = 4
			} else {
				code = 130
			}
		}
		if result.Status == "" {
			result.Status = "BLOCKED"
		}
		return emitResult(out, *format, result, code)
	}
	if f.NArg() != 0 || (*format != "json" && *format != "text") {
		result.Status = "USAGE_ERROR"
		return finish(fmt.Errorf("unexpected positional argument or format"), 2)
	}
	if modeErr != nil {
		result.Status = "USAGE_ERROR"
		return finish(modeErr, 2)
	}
	recovery := reconcile != "" || restore != ""
	if recovery {
		invalid := reconcile != "" && restore != ""
		f.Visit(func(v *flag.Flag) {
			if v.Name != "out" && v.Name != "format" && v.Name != "reconcile" && v.Name != "restore-from" {
				invalid = true
			}
		})
		if invalid {
			result.Status = "USAGE_ERROR"
			return finish(fmt.Errorf("recovery accepts only --out, --format and one of --reconcile or --restore-from"), 2)
		}
	}
	if command == "plan" && output == "" {
		result.Status = "USAGE_ERROR"
		return finish(fmt.Errorf("out must name a new run directory"), 2)
	}
	if adapter == nil {
		adapter = NewShopify()
	}
	if snapshotPath != "" {
		var offline SnapshotAdapter
		if err := readDocument(snapshotPath, &offline); err != nil {
			return finish(err, 2)
		}
		adapter = &offline
	}
	if command == "doctor" {
		cfg, err := LoadConfig(configPath)
		if err != nil {
			result.Status = "NEEDS_SETUP"
			return finish(err, 2)
		}
		selected, err := SelectStores(cfg, stores)
		if err != nil {
			return finish(err, 2)
		}
		result.Status = "READY"
		result.Observations = map[string]string{}
		for _, s := range selected {
			value, ok := os.LookupEnv(s.Auth.AccessTokenEnv)
			if !ok || strings.TrimSpace(value) == "" {
				result.Status = "NEEDS_SETUP"
				result.Observations[s.ID] = "token environment variable missing"
			} else {
				result.Observations[s.ID] = "token environment variable present (not authenticated)"
			}
		}
		if result.Status == "NEEDS_SETUP" {
			return finish(nil, 2)
		}
		return finish(nil, 0)
	}
	if command == "plan" {
		var p Plan
		var err error
		if recovery {
			parent := reconcile
			if restore != "" {
				parent = restore
				if filepath.Base(parent) != "plan.json" {
					parent = filepath.Join(parent, "plan.json")
				}
			}
			run, openErr := OpenRun(parent)
			if openErr != nil {
				return finish(openErr, 3)
			}
			old, receipt, loadErr := run.Load()
			closeErr := run.Close()
			if err = errors.Join(loadErr, closeErr); err != nil {
				return finish(err, 3)
			}
			p, err = Recovery(ctx, old, receipt, adapter, restore != "")
		} else {
			cfg, loadErr := LoadConfig(configPath)
			if loadErr != nil {
				return finish(loadErr, 2)
			}
			var in Input
			if err = readDocument(inputPath, &in); err != nil {
				return finish(err, 2)
			}
			if live, ok := adapter.(*Shopify); ok {
				selected, selectErr := SelectStores(cfg, stores)
				if selectErr != nil {
					return finish(selectErr, 2)
				}
				sources := map[string]bool{}
				for _, m := range in.Metafields {
					if m.From != nil {
						sources[m.From.Store] = true
					}
				}
				for _, m := range in.Metaobjects {
					if m.From != nil {
						sources[m.From.Store] = true
					}
				}
				for _, s := range cfg.Stores {
					if s.Enabled && sources[s.ID] {
						selected = append(selected, s)
					}
				}
				for _, s := range selected {
					if v, found := live.LookupEnv(s.Auth.AccessTokenEnv); !found || strings.TrimSpace(v) == "" {
						result.Status = "NEEDS_SETUP"
						return finish(fmt.Errorf("%s: set %s in the process environment and retry plan", s.ID, s.Auth.AccessTokenEnv), 2)
					}
				}
			}
			absolute, absErr := filepath.Abs(configPath)
			if absErr != nil {
				return finish(absErr, 2)
			}
			p, err = BuildPlan(ctx, cfg, in, adapter, PlanOptions{Stores: stores, OnMissing: onMissing, Parallel: parallel, RequireCAS: requireCAS, Offline: snapshotPath != "", ConfigPath: absolute, Recipe: recipe, Channel: channel, Platform: platform, Version: version})
		}
		if err != nil {
			return finish(err, 3)
		}
		run, err := CreateRun(output, p)
		if err != nil {
			return finish(err, 3)
		}
		_, receipt, loadErr := run.Load()
		closeErr := run.Close()
		if err = errors.Join(loadErr, closeErr); err != nil {
			return finish(err, 3)
		}
		result = resultFor(p, receipt, command, run.Dir)
		if len(p.Blockers) > 0 {
			return finish(nil, 3)
		}
		return finish(nil, 0)
	}
	if planPath == "" {
		return finish(fmt.Errorf("plan path required"), 2)
	}
	run, err := OpenRun(planPath)
	if err != nil {
		return finish(err, 3)
	}
	p, receipt, err := run.Load()
	if err == nil {
		switch command {
		case "inspect":
			result = resultFor(p, receipt, command, run.Dir)
		case "readback":
			if p.Executable && snapshotPath != "" || !p.Executable && snapshotPath == "" {
				err = fmt.Errorf("offline readback requires a snapshot; executable plans require the real adapter")
			} else {
				result, err = Readback(ctx, p, receipt, adapter)
			}
		case "apply":
			if !execute && expected != "" {
				err = fmt.Errorf("expect-plan requires execute")
			} else {
				result, err = Apply(ctx, run, adapter, execute, expected)
			}
		}
	}
	err = errors.Join(err, run.Close())
	code := 0
	if err != nil {
		code = 1
		if result.Status == "" || result.Status == "BLOCKED" {
			code = 3
		}
	}
	if result.Status == "PARTIAL" || result.HasUnknown || result.Status == "NEEDS_ATTENTION" {
		code = 4
	}
	return finish(err, code)
}
func readDocument(path string, value any) error {
	file, err := os.Open(path)
	if err != nil {
		return fmt.Errorf("open input: %w", err)
	}
	raw, readErr := io.ReadAll(io.LimitReader(file, maxDocument+1))
	closeErr := file.Close()
	if err = errors.Join(readErr, closeErr); err != nil {
		return err
	}
	return Decode(raw, value)
}
func emitResult(out io.Writer, format string, result Result, code int) int {
	var err error
	if format == "text" {
		_, err = io.WriteString(out, formatText(result))
	} else {
		err = json.NewEncoder(out).Encode(result)
	}
	if err != nil {
		return 1
	}
	return code
}

// Show the selected changes, not the entire object captured for drift checks.
func formatText(r Result) string {
	var out strings.Builder
	fmt.Fprintf(&out, "%s: %s\n", r.Command, r.Status)
	for _, binding := range r.Bindings {
		fmt.Fprintf(&out, "%s  %s  %s\n", binding.Store.ID, binding.Identity.Domain, binding.Identity.AppID)
	}
	for _, op := range r.Operations {
		resource := op.Resource
		fmt.Fprintf(&out, "%s  %s  %s", op.ID, op.Action, op.Guard)
		if op.Before.Status == "ACTIVE" && op.Action == "update" {
			out.WriteString("  ACTIVE (may affect the storefront immediately)")
		} else if op.Action == "create" && op.Before.Definition != nil && op.Before.Definition.Publishable {
			out.WriteString("  DRAFT")
		}
		out.WriteByte('\n')
		for _, key := range slices.Sorted(maps.Keys(op.Desired)) {
			name := resource.Type + "/" + resource.Handle + "." + key
			if resource.Kind == "metafield" {
				name = resource.OwnerID + " " + resource.Namespace + "." + resource.Key
			}
			before := "<missing>"
			if old, ok := op.Before.Fields[key]; ok {
				before = strconv.Quote(old.Value)
			}
			after := strconv.Quote(op.Desired[key].Value)
			if refs, ok := op.References[key]; ok {
				ids := []string{}
				for _, ref := range refs {
					if ref.OperationID != "" {
						ids = append(ids, "ref:"+ref.OperationID)
					} else {
						ids = append(ids, ref.Resolved.ID)
					}
				}
				after = "[" + strings.Join(ids, ", ") + "]"
			}
			fmt.Fprintf(&out, "  %s  %s -> %s\n", name, before, after)
		}
	}
	for _, id := range slices.Sorted(maps.Keys(r.Observations)) {
		fmt.Fprintf(&out, "%s  %s\n", id, r.Observations[id])
	}
	for _, id := range slices.Sorted(maps.Keys(r.Outcomes)) {
		if item := r.Outcomes[id]; item.Status != "PLANNED" {
			fmt.Fprintf(&out, "%s  %s %s\n", id, item.Status, item.Error)
		}
	}
	for _, reason := range r.Blockers {
		fmt.Fprintln(&out, "blocked:", reason)
	}
	if r.Error != "" {
		fmt.Fprintln(&out, r.Error)
	}
	if r.PlanPath != "" {
		fmt.Fprintln(&out, "plan:", r.PlanPath)
	}
	if r.PlanSHA != "" {
		fmt.Fprintln(&out, "sha256:", r.PlanSHA)
	}
	if r.NextAction != "" {
		fmt.Fprintln(&out, "next:", r.NextAction)
	}
	return out.String()
}
