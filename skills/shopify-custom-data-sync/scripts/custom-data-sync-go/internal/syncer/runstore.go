package syncer

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

type RunStore struct {
	root *os.Root
	Dir  string
}

func checkPath(path string) error {
	absolute, err := filepath.Abs(path)
	if err != nil {
		return err
	}
	current := filepath.VolumeName(absolute) + string(os.PathSeparator)
	for _, part := range strings.Split(strings.TrimPrefix(absolute, current), string(os.PathSeparator)) {
		current = filepath.Join(current, part)
		info, err := os.Lstat(current)
		if errors.Is(err, os.ErrNotExist) {
			continue
		}
		if err != nil {
			return err
		}
		if info.Mode()&os.ModeSymlink != 0 {
			return fmt.Errorf("symlink path is not allowed")
		}
	}
	return nil
}
func CreateRun(dir string, p Plan) (*RunStore, error) {
	if err := ValidatePlan(p); err != nil {
		return nil, err
	}
	absolute, err := filepath.Abs(dir)
	if err != nil {
		return nil, err
	}
	if err = checkPath(absolute); err != nil {
		return nil, err
	}
	if err = os.MkdirAll(filepath.Dir(absolute), 0700); err != nil {
		return nil, fmt.Errorf("create run parent: %w", err)
	}
	if err = os.Mkdir(absolute, 0700); err != nil {
		return nil, fmt.Errorf("run directory must be new: %w", err)
	}
	run, err := OpenRun(filepath.Join(absolute, "plan.json"))
	if err != nil {
		return nil, err
	}
	receipt := Receipt{SchemaVersion: 1, PlanSHA: p.SHA, Status: "PLANNED", Operations: map[string]Outcome{}}
	for _, op := range p.Operations {
		receipt.Operations[op.ID] = Outcome{Status: "PLANNED"}
	}
	if len(p.Blockers) > 0 {
		receipt.Status = "BLOCKED"
	}
	if err = run.atomicJSON("plan.json", p); err == nil {
		err = run.Save(receipt, "created")
	}
	if err != nil {
		closeErr := run.Close()
		return nil, errors.Join(err, closeErr)
	}
	return run, nil
}
func OpenRun(planPath string) (*RunStore, error) {
	absolute, err := filepath.Abs(planPath)
	if err != nil {
		return nil, err
	}
	if filepath.Base(absolute) != "plan.json" {
		return nil, fmt.Errorf("plan path must end with plan.json")
	}
	if err = checkPath(absolute); err != nil {
		return nil, err
	}
	dir := filepath.Dir(absolute)
	info, err := os.Stat(dir)
	if err != nil {
		return nil, fmt.Errorf("open run: %w", err)
	}
	if !info.IsDir() || info.Mode().Perm()&0077 != 0 {
		return nil, fmt.Errorf("run directory must have owner-only permissions")
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		return nil, err
	}
	return &RunStore{root: root, Dir: dir}, nil
}
func (r *RunStore) Close() error { return r.root.Close() }
func (r *RunStore) checkFile(name string) error {
	info, err := r.root.Lstat(name)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	if !info.Mode().IsRegular() || info.Mode().Perm()&0077 != 0 {
		return fmt.Errorf("artifact must be a regular owner-only file")
	}
	return nil
}
func (r *RunStore) read(name string, value any) error {
	if err := r.checkFile(name); err != nil {
		return err
	}
	file, err := r.root.Open(name)
	if err != nil {
		return err
	}
	raw, readErr := io.ReadAll(io.LimitReader(file, maxDocument+1))
	closeErr := file.Close()
	if err = errors.Join(readErr, closeErr); err != nil {
		return err
	}
	return Decode(raw, value)
}
func (r *RunStore) atomicJSON(name string, value any) error {
	if err := r.checkFile(name); err != nil {
		return err
	}
	raw, err := json.MarshalIndent(value, "", "  ")
	if err != nil {
		return err
	}
	if len(raw) > maxDocument {
		return fmt.Errorf("artifact exceeds 16 MiB")
	}
	token := make([]byte, 16)
	if _, err = rand.Read(token); err != nil {
		return err
	}
	tmp := ".write-" + hex.EncodeToString(token)
	file, err := r.root.OpenFile(tmp, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if err != nil {
		return err
	}
	_, writeErr := file.Write(append(raw, '\n'))
	syncErr := file.Sync()
	closeErr := file.Close()
	if err = errors.Join(writeErr, syncErr, closeErr); err != nil {
		removeErr := r.root.Remove(tmp)
		return errors.Join(err, removeErr)
	}
	if err = r.root.Rename(tmp, name); err != nil {
		removeErr := r.root.Remove(tmp)
		return errors.Join(err, removeErr)
	}
	dir, err := r.root.Open(".")
	if err != nil {
		return err
	}
	return errors.Join(dir.Sync(), dir.Close())
}
func (r *RunStore) Load() (Plan, Receipt, error) {
	var p Plan
	var receipt Receipt
	if err := r.read("plan.json", &p); err != nil {
		return p, receipt, err
	}
	if err := ValidatePlan(p); err != nil {
		return p, receipt, err
	}
	if err := r.read("receipt.json", &receipt); err != nil {
		return p, receipt, err
	}
	saved := receipt.SHA
	receipt.SHA = ""
	digest := hash(receipt)
	receipt.SHA = saved
	if saved != digest || receipt.PlanSHA != p.SHA || receipt.SchemaVersion != 1 || len(receipt.Operations) != len(p.Operations) {
		return p, receipt, fmt.Errorf("receipt integrity mismatch")
	}
	for _, op := range p.Operations {
		entry, ok := receipt.Operations[op.ID]
		if !ok {
			return p, receipt, fmt.Errorf("receipt scope mismatch")
		}
		switch entry.Status {
		case "PLANNED", "NOOP", "WRITE_INTENT", "WRITE_ACCEPTED", "VERIFIED", "FAILED", "UNKNOWN", "SKIPPED_AFTER_FAILURE":
		default:
			return p, receipt, fmt.Errorf("invalid receipt operation status")
		}
		if (entry.Status == "WRITE_INTENT" || entry.Status == "WRITE_ACCEPTED" || entry.Status == "VERIFIED" || entry.Status == "UNKNOWN") && !receipt.HasIntent {
			return p, receipt, fmt.Errorf("receipt intent mismatch")
		}
	}
	return p, receipt, nil
}
func (r *RunStore) Save(receipt Receipt, event string) error {
	receipt.SHA = ""
	receipt.SHA = hash(receipt)
	// Persist intent before making the event visible. A failed append also stops execution.
	if err := r.atomicJSON("receipt.json", receipt); err != nil {
		return fmt.Errorf("persist receipt: %w", err)
	}
	if err := r.checkFile("attempts.jsonl"); err != nil {
		return err
	}
	file, err := r.root.OpenFile("attempts.jsonl", os.O_WRONLY|os.O_CREATE|os.O_APPEND, 0600)
	if err != nil {
		return err
	}
	raw, err := json.Marshal(map[string]string{"event": event, "planSHA": receipt.PlanSHA, "receiptSHA": receipt.SHA, "status": receipt.Status})
	if err != nil {
		return errors.Join(err, file.Close())
	}
	_, writeErr := file.Write(append(raw, '\n'))
	return errors.Join(writeErr, file.Sync(), file.Close())
}
func (r *RunStore) acquire() error {
	file, err := r.root.OpenFile(".apply-lock", os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if err != nil {
		return fmt.Errorf("run is locked; inspect and reconcile instead of removing lock: %w", err)
	}
	return errors.Join(file.Sync(), file.Close())
}
func (r *RunStore) release() error { return r.root.Remove(".apply-lock") }

func ValidatePlan(p Plan) error {
	if p.SchemaVersion != 1 || p.SHA == "" || p.SHA != planHash(p) || p.Parallel < 1 || p.Parallel > 64 || (p.OnMissing != "error" && p.OnMissing != "create") {
		return fmt.Errorf("plan integrity or schema mismatch")
	}
	stores := map[string]bool{}
	config := Config{SchemaVersion: 1}
	for _, b := range p.Bindings {
		config.Stores = append(config.Stores, b.Store)
		stores[b.Store.ID] = true
		if b.Identity.Domain != b.Store.ShopifyStore+".myshopify.com" {
			return fmt.Errorf("plan identity mismatch")
		}
	}
	if len(p.Bindings) > 0 {
		if err := ValidateConfig(config); err != nil {
			return err
		}
	}
	if len(p.Bindings) == 0 && len(p.Blockers) == 0 {
		return fmt.Errorf("plan has no target bindings")
	}
	// Blocked plans retain unresolved input evidence for inspection; Apply always
	// rejects them before any network operation. They cannot become executable by editing a flag.
	if len(p.Blockers) > 0 {
		return nil
	}
	for _, op := range p.Operations {
		if !stores[op.StoreID] || !strings.HasPrefix(op.ID, op.StoreID+"/") || !namePattern.MatchString(strings.TrimPrefix(op.ID, op.StoreID+"/")) {
			return fmt.Errorf("operation is outside plan scope")
		}
		switch op.Resource.Kind {
		case "metafield":
			if !merchantName(op.Resource.Namespace) || !namePattern.MatchString(op.Resource.Key) || !validGID(op.Resource.OwnerKind, op.Resource.OwnerID) || op.Resource.OwnerKind == "metaobject" || len(op.Desired) != 1 {
				return fmt.Errorf("invalid metafield operation")
			}
			if _, ok := op.Desired["value"]; !ok {
				return fmt.Errorf("invalid metafield value key")
			}
		case "metaobject":
			if !merchantName(op.Resource.Type) || !namePattern.MatchString(op.Resource.Handle) {
				return fmt.Errorf("invalid metaobject operation")
			}
		default:
			return fmt.Errorf("unsupported resource kind")
		}
		for key, f := range op.Desired {
			if !namePattern.MatchString(key) || !supportedType(f.Type) || f.Digest != "" {
				return fmt.Errorf("invalid desired field")
			}
			if isReference(f.Type) {
				if _, ok := op.References[key]; !ok || f.Value != "" {
					return fmt.Errorf("reference must use typed bindings")
				}
			} else {
				canonical, err := canonicalField(f)
				if err != nil || canonical.Value != f.Value {
					return fmt.Errorf("noncanonical desired field")
				}
			}
		}
		dependencies := []string{}
		for key, refs := range op.References {
			if !isReference(op.Desired[key].Type) {
				return fmt.Errorf("unexpected references")
			}
			for _, ref := range refs {
				if ref.OperationID != "" {
					dependencies = appendUnique(dependencies, ref.OperationID)
				} else if !validGID(ref.Resolved.Kind, ref.Resolved.ID) || ref.Resolved.Kind != referenceKind(op.Desired[key].Type) {
					return fmt.Errorf("invalid resolved reference")
				}
			}
		}
		sortStrings := func(v []string) string {
			copy := append([]string{}, v...)
			sort.Strings(copy)
			return strings.Join(copy, "\n")
		}
		if sortStrings(dependencies) != sortStrings(op.DependsOn) {
			return fmt.Errorf("reference dependency mismatch")
		}
	}
	copy := p
	copy.Operations = append([]Operation{}, p.Operations...)
	if err := orderOperations(&copy); err != nil {
		if len(p.Blockers) == 0 {
			return err
		}
	} else if !equal(copy.Operations, p.Operations) {
		return fmt.Errorf("plan dependency order mismatch")
	}
	return nil
}
