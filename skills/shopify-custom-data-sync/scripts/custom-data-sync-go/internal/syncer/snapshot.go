package syncer

import (
	"context"
	"fmt"
)

// SnapshotAdapter is deliberately read-only. Its plans are always non-executable.
type SnapshotAdapter struct {
	SchemaVersion int `json:"schemaVersion"`
	Stores        []struct {
		StoreID  string   `json:"storeId"`
		Identity Identity `json:"identity"`
	} `json:"stores"`
	Resources []struct {
		StoreID  string   `json:"storeId"`
		Resource Resource `json:"resource"`
		Snapshot Snapshot `json:"snapshot"`
	} `json:"resources"`
	Locators []struct {
		StoreID  string   `json:"storeId"`
		Locator  Locator  `json:"locator"`
		Resolved Resolved `json:"resolved"`
	} `json:"locators"`
}

func (a *SnapshotAdapter) Identity(ctx context.Context, s Store) (Identity, error) {
	if err := ctx.Err(); err != nil {
		return Identity{}, err
	}
	if a.SchemaVersion != 1 {
		return Identity{}, fmt.Errorf("unsupported snapshot version")
	}
	var found *Identity
	for _, e := range a.Stores {
		if e.StoreID == s.ID {
			if found != nil {
				return Identity{}, fmt.Errorf("duplicate snapshot identity")
			}
			v := e.Identity
			found = &v
		}
	}
	if found == nil {
		return Identity{}, fmt.Errorf("snapshot identity missing")
	}
	return *found, nil
}
func (a *SnapshotAdapter) Resolve(ctx context.Context, s Store, l Locator) (Resolved, error) {
	l, err := locatorFor(l, s.ID)
	if err != nil {
		return Resolved{}, err
	}
	if l.Kind == "shop" {
		i, err := a.Identity(ctx, s)
		return Resolved{ID: i.ShopID, Kind: "shop"}, err
	}
	var found *Resolved
	for _, e := range a.Locators {
		if e.StoreID == s.ID && (equal(l, e.Locator) || (l.GID != "" && l.GID == e.Resolved.ID && l.Kind == e.Resolved.Kind)) {
			if found != nil {
				return Resolved{}, fmt.Errorf("ambiguous snapshot locator")
			}
			v := e.Resolved
			found = &v
		}
	}
	if found == nil || !validGID(l.Kind, found.ID) || (l.Kind == "metaobject" && !merchantName(found.Type)) {
		return Resolved{}, fmt.Errorf("snapshot locator missing or invalid")
	}
	return *found, nil
}
func (a *SnapshotAdapter) Read(ctx context.Context, s Store, r Resource) (Snapshot, error) {
	if err := ctx.Err(); err != nil {
		return Snapshot{}, err
	}
	var found *Snapshot
	for _, e := range a.Resources {
		if e.StoreID == s.ID && equal(e.Resource, r) {
			if found != nil {
				return Snapshot{}, fmt.Errorf("duplicate snapshot resource")
			}
			v := e.Snapshot
			found = &v
		}
	}
	if found == nil {
		return Snapshot{}, fmt.Errorf("snapshot resource missing (absence must be explicit)")
	}
	return *found, nil
}
func (a *SnapshotAdapter) Write(context.Context, Store, Operation, map[string]Field) (string, error) {
	return "", &WriteError{Message: "snapshot adapter cannot write"}
}
