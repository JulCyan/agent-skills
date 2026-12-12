package syncer

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"
)

// Recovery creates a fresh plan. It never changes the old receipt or attributes
// a later observed match to an earlier unknown write.
func Recovery(ctx context.Context, old Plan, receipt Receipt, a Adapter, restore bool) (Plan, error) {
	if err := ValidatePlan(old); err != nil {
		return Plan{}, err
	}
	if !old.Executable || len(old.Blockers) > 0 {
		return Plan{}, fmt.Errorf("recovery requires a valid executable parent plan")
	}
	states, err := preflight(ctx, old, a, false)
	if err != nil {
		return Plan{}, err
	}
	var p Plan
	raw, err := json.Marshal(old)
	if err != nil {
		return p, err
	}
	if err = Decode(raw, &p); err != nil {
		return p, err
	}
	p.ParentSHA = old.SHA
	p.CreatedAt = time.Now().UTC().Format(time.RFC3339Nano)
	p.SHA = ""
	if restore && receipt.HasUnknown {
		p.Blockers = append(p.Blockers, "restore is blocked while parent receipt contains unknown evidence")
	}
	bindings := map[string]Binding{}
	for _, b := range p.Bindings {
		bindings[b.Store.ID] = b
	}
	for i := range p.Operations {
		op := &p.Operations[i]
		original := old.Operations[i]
		current := states[op.ID]
		outcome := receipt.Operations[op.ID]
		if !sameResource(original, outcome, current) {
			p.Blockers = append(p.Blockers, op.ID+": resource ID changed")
			continue
		}
		if restore {
			if outcome.Status != "VERIFIED" && outcome.Status != "NOOP" {
				p.Blockers = append(p.Blockers, op.ID+": restore requires verified after state")
				continue
			}
			if !original.Before.Exists || outcome.After == nil || !equal(current, *outcome.After) {
				p.Blockers = append(p.Blockers, op.ID+": created, missing evidence or changed after state cannot be restored")
				continue
			}
			op.Desired = map[string]Field{}
			op.References = map[string][]Reference{}
			op.DependsOn = nil
			for key := range original.Desired {
				before, ok := original.Before.Fields[key]
				if !ok {
					p.Blockers = append(p.Blockers, op.ID+": absent before field requires unsupported deletion")
					continue
				}
				f, err := canonicalField(before)
				if err != nil {
					p.Blockers = append(p.Blockers, op.ID+": unsupported before value")
					continue
				}
				f.Digest = ""
				if isReference(f.Type) {
					ids := []string{f.Value}
					if strings.HasPrefix(f.Type, "list.") {
						if err = Decode([]byte(f.Value), &ids); err != nil {
							return p, err
						}
					}
					refs := []Reference{}
					for _, id := range ids {
						r, err := a.Resolve(ctx, bindings[op.StoreID].Store, Locator{Kind: referenceKind(f.Type), GID: id, Store: op.StoreID})
						if err != nil || !validGID(referenceKind(f.Type), r.ID) {
							return p, fmt.Errorf("restore reference unavailable")
						}
						refs = append(refs, Reference{Resolved: r})
					}
					op.References[key] = refs
					f.Value = ""
				}
				op.Desired[key] = f
			}
		} else {
			desired, materializeErr := materialize(original, states)
			observed := materializeErr == nil && matchesDesired(original, current, desired, false)
			if !observed && (outcome.Status == "VERIFIED" || outcome.Status == "NOOP" || !equal(current, original.Before)) {
				p.Blockers = append(p.Blockers, op.ID+": current state conflicts with frozen before/desired; inspect manual changes")
				continue
			}
		}
		op.Before = current
		options := PlanOptions{OnMissing: p.OnMissing, RequireCAS: false}
		if err = prepareOperation(op, options, bindings[op.StoreID].Identity); err != nil {
			p.Blockers = append(p.Blockers, op.ID+": "+err.Error())
			continue
		}
		desired, err := materialize(*op, states)
		if err == nil && matchesDesired(*op, current, desired, false) {
			op.Action = "noop"
		}
		if p.RequireCAS && op.Resource.Kind == "metaobject" && op.Action != "noop" {
			p.Blockers = append(p.Blockers, op.ID+": stable metaobject API cannot satisfy require-cas")
		}
	}
	if err = orderOperations(&p); err != nil {
		p.Blockers = append(p.Blockers, err.Error())
	}
	operations := map[string]Operation{}
	for _, op := range p.Operations {
		operations[op.ID] = op
	}
	for _, op := range p.Operations {
		if err = validateReferenceBindings(op, operations); err != nil {
			p.Blockers = append(p.Blockers, op.ID+": "+err.Error())
		}
	}
	p.SHA = planHash(p)
	return p, nil
}
