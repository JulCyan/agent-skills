package syncer

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"sort"
	"sync"
)

func resultFor(p Plan, receipt Receipt, command, path string) Result {
	counts := map[string]int{}
	for _, outcome := range receipt.Operations {
		counts[outcome.Status]++
	}
	result := Result{SchemaVersion: 1, Command: command, Status: receipt.Status, PlanSHA: p.SHA, Counts: counts, Blockers: p.Blockers, HasUnknown: receipt.HasUnknown, Bindings: p.Bindings}
	result.Outcomes = receipt.Operations
	if command != "apply" || receipt.Status == "PREVIEWED" {
		result.Operations = p.Operations
	}
	if path != "" {
		result.PlanPath = filepath.Join(path, "plan.json")
		result.ReceiptPath = filepath.Join(path, "receipt.json")
	}
	if len(p.Blockers) > 0 {
		result.NextAction = "fix the blockers and create a new plan"
		return result
	}
	if !p.Executable {
		result.NextAction = "offline snapshot only; inspect this plan or create a new plan with your own store config and input"
		return result
	}
	switch receipt.Status {
	case "PLANNED":
		result.NextAction = "review plan, then apply preview"
	case "PREVIEWED":
		result.NextAction = "execute only within user-authorized scope with matching expect-plan"
	case "SUCCEEDED", "NOOP":
		result.NextAction = "readback can independently verify current state"
	default:
		result.NextAction = "inspect and readback, then create a new reconcile plan"
	}
	return result
}
func preflight(ctx context.Context, p Plan, a Adapter, compareBefore bool) (map[string]Snapshot, error) {
	states := map[string]Snapshot{}
	if err := ctx.Err(); err != nil {
		return states, err
	}
	stores := map[string]Store{}
	for _, b := range p.Bindings {
		identity, err := a.Identity(ctx, b.Store)
		if err != nil {
			return states, fmt.Errorf("target identity unavailable")
		}
		sort.Strings(identity.Scopes)
		if !equal(identity, b.Identity) {
			return states, fmt.Errorf("shop or app identity/scopes changed")
		}
		stores[b.Store.ID] = b.Store
	}
	for _, op := range p.Operations {
		current, err := a.Read(ctx, stores[op.StoreID], op.Resource)
		if err != nil {
			return states, fmt.Errorf("target preflight read failed for %s", op.ID)
		}
		if compareBefore && !equal(current, op.Before) {
			return states, fmt.Errorf("target drift for %s", op.ID)
		}
		for _, refs := range op.References {
			for _, ref := range refs {
				if ref.OperationID != "" {
					continue
				}
				resolved, err := a.Resolve(ctx, stores[op.StoreID], Locator{Kind: ref.Resolved.Kind, GID: ref.Resolved.ID, Store: op.StoreID})
				if err != nil || !equal(resolved, ref.Resolved) {
					return states, fmt.Errorf("reference identity drift for %s", op.ID)
				}
			}
		}
		states[op.ID] = current
	}
	return states, nil
}
func Apply(ctx context.Context, run *RunStore, a Adapter, execute bool, expected string) (result Result, err error) {
	if err = run.acquire(); err != nil {
		return Result{SchemaVersion: 1, Command: "apply", Status: "BLOCKED"}, err
	}
	keepLock := false
	defer func() {
		if !keepLock {
			if releaseErr := run.release(); releaseErr != nil {
				err = errors.Join(err, releaseErr)
				result.Status = "NEEDS_ATTENTION"
			}
		}
	}()
	p, receipt, err := run.Load()
	if err != nil {
		return Result{SchemaVersion: 1, Command: "apply", Status: "BLOCKED"}, err
	}
	result = resultFor(p, receipt, "apply", run.Dir)
	if len(p.Blockers) > 0 {
		return blockedResult(result), fmt.Errorf("resolve all plan blockers before applying")
	}
	if !p.Executable {
		return blockedResult(result), fmt.Errorf("snapshot plans are read-only")
	}
	if receipt.HasIntent {
		return blockedResult(result), fmt.Errorf("a write was already attempted for this plan")
	}
	if execute && (expected != p.SHA || receipt.PreviewSHA != p.SHA) {
		return blockedResult(result), fmt.Errorf("execute requires matching preview and expect-plan")
	}
	if _, err = preflight(ctx, p, a, true); err != nil {
		result.Status = "BLOCKED"
		result.NextAction = "check the target state and create a new plan"
		return result, err
	}
	if !execute {
		receipt.Status = "PREVIEWED"
		receipt.PreviewSHA = p.SHA
		if err = run.Save(receipt, "preview"); err != nil {
			return blockedResult(result), err
		}
		return resultFor(p, receipt, "apply", run.Dir), nil
	}
	var mu sync.Mutex
	var wg sync.WaitGroup
	nextStore := 0
	failed := false
	var failure error
	record := func(id string, outcome Outcome, event string) error {
		// Caller holds mu. Every mutation crosses a durable intent checkpoint.
		receipt.Operations[id] = outcome
		if outcome.Status == "WRITE_INTENT" {
			receipt.HasIntent = true
			keepLock = true
		}
		if outcome.Status == "UNKNOWN" {
			receipt.HasUnknown = true
		}
		if saveErr := run.Save(receipt, event); saveErr != nil {
			failed = true
			receipt.HasUnknown = receipt.HasIntent
			failure = errors.Join(failure, fmt.Errorf("evidence persistence failed"))
			return saveErr
		}
		return nil
	}
	worker := func() {
		defer wg.Done()
		for {
			mu.Lock()
			if failed || nextStore >= len(p.Bindings) || ctx.Err() != nil {
				mu.Unlock()
				return
			}
			binding := p.Bindings[nextStore]
			nextStore++
			mu.Unlock()
			states := map[string]Snapshot{}
			for _, op := range p.Operations {
				if op.StoreID != binding.Store.ID {
					continue
				}
				mu.Lock()
				stop := failed || ctx.Err() != nil
				mu.Unlock()
				if stop {
					return
				}
				desired, opErr := materialize(op, states)
				if opErr == nil {
					current, readErr := a.Read(ctx, binding.Store, op.Resource)
					if readErr != nil {
						opErr = fmt.Errorf("immediate prewrite read failed")
					} else if !equal(current, op.Before) {
						opErr = fmt.Errorf("prewrite drift")
					}
				}
				if opErr != nil {
					mu.Lock()
					failed = true
					failure = errors.Join(failure, opErr)
					recordErr := record(op.ID, Outcome{Status: "FAILED", Error: opErr.Error()}, "prewrite-failed")
					if recordErr != nil {
						failure = errors.Join(failure, recordErr)
					}
					mu.Unlock()
					return
				}
				if matchesDesired(op, op.Before, desired, false) {
					states[op.ID] = op.Before
					mu.Lock()
					saveErr := record(op.ID, Outcome{Status: "NOOP", After: &op.Before}, "noop")
					mu.Unlock()
					if saveErr != nil {
						return
					}
					continue
				}
				if p.RequireCAS && op.Resource.Kind == "metaobject" {
					mu.Lock()
					failed = true
					failure = fmt.Errorf("metaobject cannot satisfy require-cas")
					mu.Unlock()
					return
				}
				mu.Lock()
				if failed {
					mu.Unlock()
					return
				}
				receipt.Status = "EXECUTING"
				saveErr := record(op.ID, Outcome{Status: "WRITE_INTENT"}, "write-intent")
				mu.Unlock()
				if saveErr != nil {
					return
				}
				mutationID, writeErr := a.Write(ctx, binding.Store, op, desired)
				if writeErr != nil {
					status := "UNKNOWN"
					var typed *WriteError
					if errors.As(writeErr, &typed) && !typed.Unknown {
						status = "FAILED"
					}
					mu.Lock()
					failed = true
					failure = errors.Join(failure, fmt.Errorf("mutation %s for %s", status, op.ID))
					saveErr = record(op.ID, Outcome{Status: status, Error: "mutation did not produce a verified result"}, "write-failed")
					mu.Unlock()
					if saveErr != nil {
						return
					}
					return
				}
				mu.Lock()
				saveErr = record(op.ID, Outcome{Status: "WRITE_ACCEPTED", WriteAccepted: true, MutationID: mutationID}, "write-accepted")
				mu.Unlock()
				// Even if recording acceptance failed, a read is still useful; no further writes start.
				after, readErr := a.Read(ctx, binding.Store, op.Resource)
				status := "VERIFIED"
				reason := ""
				if readErr != nil {
					status = "UNKNOWN"
					reason = "readback failed"
				} else if mutationID == "" || after.ID != mutationID || (op.Before.Exists && op.Before.ID != after.ID) {
					status = "FAILED"
					reason = "readback ID differs from mutation result"
				} else if !matchesDesired(op, after, desired, true) {
					status = "FAILED"
					reason = "readback mismatch"
				}
				mu.Lock()
				if status != "VERIFIED" || saveErr != nil {
					failed = true
					failure = errors.Join(failure, fmt.Errorf("verification or evidence failed for %s", op.ID))
				}
				outcome := Outcome{Status: status, Error: reason, WriteAccepted: true, MutationID: mutationID}
				if readErr == nil {
					outcome.After = &after
				}
				recordErr := record(op.ID, outcome, "readback")
				if recordErr != nil {
					failure = errors.Join(failure, recordErr)
				}
				mu.Unlock()
				if status != "VERIFIED" || saveErr != nil || recordErr != nil {
					return
				}
				states[op.ID] = after
			}
		}
	}
	workers := p.Parallel
	if workers > len(p.Bindings) {
		workers = len(p.Bindings)
	}
	for i := 0; i < workers; i++ {
		wg.Add(1)
		go worker()
	}
	wg.Wait()
	if ctx.Err() != nil {
		failure = errors.Join(failure, ctx.Err())
	}
	verified := 0
	accepted := 0
	noop := 0
	for id, outcome := range receipt.Operations {
		if outcome.WriteAccepted {
			accepted++
		}
		if outcome.Status == "VERIFIED" {
			verified++
		}
		if outcome.Status == "NOOP" {
			noop++
		}
		if outcome.Status == "PLANNED" {
			receipt.Operations[id] = Outcome{Status: "SKIPPED_AFTER_FAILURE"}
		}
	}
	switch {
	case failure == nil && verified+noop == len(p.Operations):
		receipt.Status = "SUCCEEDED"
		if verified == 0 {
			receipt.Status = "NOOP"
		}
	case receipt.HasUnknown:
		receipt.Status = "NEEDS_ATTENTION"
	case verified > 0 || accepted > 0:
		receipt.Status = "PARTIAL"
	case ctx.Err() != nil:
		receipt.Status = "CANCELLED"
	default:
		receipt.Status = "FAILED"
	}
	if saveErr := run.Save(receipt, "complete"); saveErr != nil {
		receipt.Status = "NEEDS_ATTENTION"
		receipt.HasUnknown = receipt.HasIntent
		failure = errors.Join(failure, fmt.Errorf("final evidence persistence failed"))
	}
	return resultFor(p, receipt, "apply", run.Dir), failure
}
func blockedResult(r Result) Result {
	if r.Status == "PREVIEWED" {
		r.NextAction = "inspect the plan and check the preview before retrying"
	}
	r.Status = "BLOCKED"
	return r
}

// A handle can be reused. Never substitute a different resource for a known ID.
func sameResource(op Operation, outcome Outcome, current Snapshot) bool {
	if op.Before.Exists && op.Before.ID != current.ID {
		return false
	}
	if outcome.MutationID != "" {
		return outcome.MutationID == current.ID
	}
	return outcome.Status != "VERIFIED" || outcome.After == nil || outcome.After.ID == current.ID
}

func Readback(ctx context.Context, p Plan, receipt Receipt, a Adapter) (Result, error) {
	result := Result{SchemaVersion: 1, Command: "readback", Status: "OBSERVED_MATCH", PlanSHA: p.SHA, Bindings: p.Bindings, Observations: map[string]string{}}
	if len(p.Blockers) > 0 || len(p.Operations) == 0 {
		result.Status = "BLOCKED"
		result.Blockers = p.Blockers
		result.NextAction = "fix the blockers and create a new plan"
		return result, fmt.Errorf("cannot verify an incomplete plan")
	}
	states, err := preflight(ctx, p, a, false)
	if err != nil {
		result.Status = "NEEDS_ATTENTION"
		return result, err
	}
	mismatch := false
	for _, op := range p.Operations {
		desired, err := materialize(op, states)
		if err != nil || !sameResource(op, receipt.Operations[op.ID], states[op.ID]) || !matchesDesired(op, states[op.ID], desired, false) {
			result.Observations[op.ID] = "MISMATCH"
			mismatch = true
		} else {
			result.Observations[op.ID] = "OBSERVED_MATCH"
		}
	}
	if mismatch {
		result.Status = "MISMATCH"
		return result, fmt.Errorf("readback differs from frozen desired state")
	}
	return result, nil
}
