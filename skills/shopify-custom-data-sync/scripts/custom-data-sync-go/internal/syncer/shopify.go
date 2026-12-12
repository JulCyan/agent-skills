package syncer

import (
	"bytes"
	"context"
	_ "embed"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"sort"
	"strings"
	"time"
)

//go:embed operations.graphql
var operationsDocument string

// HTTP and environment are injected for tests. The production endpoint is always
// derived from a validated myshopify store handle; redirects are never followed.
type Shopify struct {
	Client    *http.Client
	LookupEnv func(string) (string, bool)
}

func NewShopify() *Shopify {
	return &Shopify{Client: &http.Client{Timeout: 30 * time.Second}, LookupEnv: os.LookupEnv}
}

func (a *Shopify) request(ctx context.Context, s Store, operation string, variables any, mutation bool, out any) error {
	fail := func(message string, unknown bool) error {
		if mutation {
			return &WriteError{Unknown: unknown, Message: message}
		}
		return fmt.Errorf("%s", message)
	}
	if err := ValidateConfig(Config{SchemaVersion: 1, Stores: []Store{s}}); err != nil {
		return fail("invalid store configuration", false)
	}
	token, ok := a.LookupEnv(s.Auth.AccessTokenEnv)
	if !ok || strings.TrimSpace(token) == "" {
		return fail("NEEDS_SETUP: required token environment variable is unset", false)
	}
	body, err := json.Marshal(map[string]any{"query": operationsDocument, "operationName": operation, "variables": variables})
	if err != nil || len(body) > 10*1024*1024 {
		return fail("request exceeds supported payload size", false)
	}
	client := *a.Client
	client.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	for attempt := 0; attempt < 3; attempt++ {
		if ctx.Err() != nil {
			return fail("request cancelled", false)
		}
		req, err := http.NewRequestWithContext(ctx, http.MethodPost, "https://"+s.ShopifyStore+".myshopify.com/admin/api/"+APIVersion+"/graphql.json", bytes.NewReader(body))
		if err != nil {
			return fail("cannot build request", false)
		}
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("X-Shopify-Access-Token", token)
		response, err := client.Do(req)
		if err != nil {
			return fail("Shopify transport failed; mutation outcome may be unknown", mutation)
		}
		raw, readErr := io.ReadAll(io.LimitReader(response.Body, maxDocument+1))
		closeErr := response.Body.Close()
		if readErr != nil || closeErr != nil || len(raw) > maxDocument {
			return fail("Shopify response unavailable or oversized", mutation)
		}
		if response.Header.Get("X-Shopify-API-Version") != APIVersion {
			return fail("actual Shopify API version does not match pinned version", mutation)
		}
		var envelope struct {
			Data   json.RawMessage `json:"data"`
			Errors []struct {
				Extensions struct {
					Code string `json:"code"`
				} `json:"extensions"`
			} `json:"errors"`
		}
		decodeErr := json.Unmarshal(raw, &envelope)
		throttled := response.StatusCode == 429
		if len(envelope.Errors) == 1 && envelope.Errors[0].Extensions.Code == "THROTTLED" {
			throttled = true
		}
		if !mutation && throttled && attempt < 2 {
			timer := time.NewTimer(time.Duration(attempt+1) * time.Second)
			select {
			case <-ctx.Done():
				timer.Stop()
				return fail("request cancelled", false)
			case <-timer.C:
			}
			continue
		}
		if response.StatusCode != http.StatusOK {
			// No automatic retry after any write request, including throttling.
			known := response.StatusCode == 401 || response.StatusCode == 403 || response.StatusCode == 429 || (response.StatusCode >= 300 && response.StatusCode < 400)
			return fail(fmt.Sprintf("Shopify HTTP status %d", response.StatusCode), mutation && !known)
		}
		if decodeErr != nil {
			return fail("invalid Shopify JSON response", mutation)
		}
		if len(envelope.Errors) > 0 {
			return fail("Shopify GraphQL request failed", mutation)
		}
		if len(envelope.Data) == 0 || string(envelope.Data) == "null" || json.Unmarshal(envelope.Data, out) != nil {
			return fail("Shopify response data missing or invalid", mutation)
		}
		return nil
	}
	return fail("Shopify read throttled", false)
}

func (a *Shopify) Identity(ctx context.Context, s Store) (Identity, error) {
	var data struct {
		Shop                   struct{ ID, MyshopifyDomain string }
		CurrentAppInstallation *struct {
			ID           string
			App          struct{ ID string }
			AccessScopes []struct{ Handle string }
		}
	}
	if err := a.request(ctx, s, "Identity", map[string]any{}, false, &data); err != nil {
		return Identity{}, err
	}
	if data.CurrentAppInstallation == nil || !validGID("shop", data.Shop.ID) || data.Shop.MyshopifyDomain != s.ShopifyStore+".myshopify.com" || data.CurrentAppInstallation.ID == "" || data.CurrentAppInstallation.App.ID == "" {
		return Identity{}, fmt.Errorf("shop/app identity unavailable or mismatched")
	}
	i := Identity{ShopID: data.Shop.ID, Domain: data.Shop.MyshopifyDomain, AppID: data.CurrentAppInstallation.App.ID, InstallationID: data.CurrentAppInstallation.ID}
	for _, scope := range data.CurrentAppInstallation.AccessScopes {
		i.Scopes = append(i.Scopes, scope.Handle)
	}
	sort.Strings(i.Scopes)
	return i, nil
}

type apiNode struct {
	ID           string
	Typename     string `json:"__typename"`
	Handle, Type string
	Definition   struct{ ID string }
}

func resolvedNode(n *apiNode, l Locator) (Resolved, error) {
	if n == nil || !validGID(l.Kind, n.ID) {
		return Resolved{}, fmt.Errorf("resource missing or wrong resource kind")
	}
	if n.Typename != "" && !strings.HasPrefix(n.ID, "gid://shopify/"+n.Typename+"/") {
		return Resolved{}, fmt.Errorf("resource type mismatch")
	}
	if l.Handle != "" && l.Handle != n.Handle {
		return Resolved{}, fmt.Errorf("exact handle did not match")
	}
	if l.Kind == "metaobject" && (!merchantName(n.Type) || n.Definition.ID == "" || (l.Type != "" && n.Type != l.Type)) {
		return Resolved{}, fmt.Errorf("metaobject must match a merchant-owned type")
	}
	return Resolved{ID: n.ID, Kind: l.Kind, Type: n.Type, Handle: n.Handle, DefinitionID: n.Definition.ID}, nil
}
func (a *Shopify) Resolve(ctx context.Context, s Store, locator Locator) (Resolved, error) {
	l, err := locatorFor(locator, s.ID)
	if err != nil {
		return Resolved{}, err
	}
	if l.Kind == "shop" {
		i, err := a.Identity(ctx, s)
		return Resolved{ID: i.ShopID, Kind: "shop"}, err
	}
	if l.GID != "" {
		var data struct{ Node *apiNode }
		if err = a.request(ctx, s, "ResolveNode", map[string]any{"id": l.GID}, false, &data); err != nil {
			return Resolved{}, err
		}
		if data.Node == nil || data.Node.ID != l.GID {
			return Resolved{}, fmt.Errorf("explicit GID not found in target store")
		}
		return resolvedNode(data.Node, l)
	}
	if l.Kind == "metaobject" {
		var data struct{ MetaobjectByHandle *apiNode }
		if err = a.request(ctx, s, "ResolveMetaobject", map[string]any{"handle": map[string]string{"type": l.Type, "handle": l.Handle}}, false, &data); err != nil {
			return Resolved{}, err
		}
		return resolvedNode(data.MetaobjectByHandle, l)
	}
	type connection struct {
		Nodes    []apiNode
		PageInfo struct{ HasNextPage bool }
	}
	var data struct{ Products, Collections, Pages connection }
	op := map[string]string{"product": "ResolveProduct", "collection": "ResolveCollection", "page": "ResolvePage"}[l.Kind]
	if op == "" {
		return Resolved{}, fmt.Errorf("unsupported handle lookup")
	}
	if err = a.request(ctx, s, op, map[string]any{"query": "handle:" + l.Handle}, false, &data); err != nil {
		return Resolved{}, err
	}
	c := data.Products
	if l.Kind == "collection" {
		c = data.Collections
	}
	if l.Kind == "page" {
		c = data.Pages
	}
	if len(c.Nodes) != 1 || c.PageInfo.HasNextPage {
		return Resolved{}, fmt.Errorf("handle lookup is missing or ambiguous")
	}
	return resolvedNode(&c.Nodes[0], l)
}

type apiDefinitionField struct {
	Key         string
	Required    bool
	Type        struct{ Name string }
	Validations []Validation
}

func (a *Shopify) Read(ctx context.Context, s Store, r Resource) (Snapshot, error) {
	if r.Kind == "metafield" {
		return a.readMetafield(ctx, s, r)
	}
	if r.Kind != "metaobject" || !merchantName(r.Type) || !namePattern.MatchString(r.Handle) {
		return Snapshot{}, fmt.Errorf("invalid metaobject target")
	}
	var data struct {
		MetaobjectByHandle *struct {
			ID, Type, Handle, UpdatedAt string
			Fields                      []struct {
				Key, Type string
				Value     *string
			}
			Capabilities struct{ Publishable *struct{ Status string } }
		}
		MetaobjectDefinitionByType *struct {
			ID, Type         string
			FieldDefinitions []apiDefinitionField
			Capabilities     struct{ Publishable struct{ Enabled bool } }
		}
	}
	if err := a.request(ctx, s, "ReadMetaobject", map[string]any{"type": r.Type, "handle": map[string]string{"type": r.Type, "handle": r.Handle}}, false, &data); err != nil {
		return Snapshot{}, err
	}
	snapshot := Snapshot{Fields: map[string]Field{}}
	if d := data.MetaobjectDefinitionByType; d != nil {
		if d.Type != r.Type || d.ID == "" {
			return Snapshot{}, fmt.Errorf("metaobject definition mismatch")
		}
		snapshot.Definition = &Definition{ID: d.ID, Type: d.Type, Fields: map[string]DefinitionField{}, Publishable: d.Capabilities.Publishable.Enabled}
		for _, f := range d.FieldDefinitions {
			snapshot.Definition.Fields[f.Key] = DefinitionField{Type: f.Type.Name, Required: f.Required, Validations: f.Validations}
		}
	}
	if m := data.MetaobjectByHandle; m != nil {
		if !validGID("metaobject", m.ID) || m.Type != r.Type || m.Handle != r.Handle {
			return Snapshot{}, fmt.Errorf("metaobject identity mismatch")
		}
		snapshot.Exists = true
		snapshot.ID = m.ID
		snapshot.UpdatedAt = m.UpdatedAt
		if m.Capabilities.Publishable != nil {
			snapshot.Status = m.Capabilities.Publishable.Status
		}
		for _, f := range m.Fields {
			if f.Value != nil {
				snapshot.Fields[f.Key] = Field{Type: f.Type, Value: *f.Value}
			}
		}
	}
	return snapshot, nil
}
func (a *Shopify) readMetafield(ctx context.Context, s Store, r Resource) (Snapshot, error) {
	owners := map[string]string{"shop": "SHOP", "product": "PRODUCT", "variant": "PRODUCTVARIANT", "collection": "COLLECTION", "page": "PAGE"}
	owner, ok := owners[r.OwnerKind]
	if !ok || !validGID(r.OwnerKind, r.OwnerID) || !merchantName(r.Namespace) || !namePattern.MatchString(r.Key) {
		return Snapshot{}, fmt.Errorf("invalid metafield target")
	}
	var data struct {
		Node *struct {
			ID        string
			Typename  string `json:"__typename"`
			Metafield *struct{ ID, Type, Value, CompareDigest string }
		}
		MetafieldDefinitions struct {
			Nodes []struct {
				ID, Namespace, Key string
				Type               struct{ Name string }
				Validations        []Validation
			}
			PageInfo struct{ HasNextPage bool }
		}
	}
	vars := map[string]any{"id": r.OwnerID, "namespace": r.Namespace, "key": r.Key, "ownerType": owner}
	if err := a.request(ctx, s, "ReadMetafield", vars, false, &data); err != nil {
		return Snapshot{}, err
	}
	if data.Node == nil || data.Node.ID != r.OwnerID || !strings.HasPrefix(r.OwnerID, "gid://shopify/"+data.Node.Typename+"/") {
		return Snapshot{}, fmt.Errorf("metafield owner missing or wrong type")
	}
	snapshot := Snapshot{Fields: map[string]Field{}}
	defs := data.MetafieldDefinitions
	if len(defs.Nodes) > 1 || defs.PageInfo.HasNextPage {
		return Snapshot{}, fmt.Errorf("ambiguous metafield definition")
	}
	if len(defs.Nodes) == 1 {
		d := defs.Nodes[0]
		if d.Namespace != r.Namespace || d.Key != r.Key || d.ID == "" {
			return Snapshot{}, fmt.Errorf("metafield definition mismatch")
		}
		snapshot.Definition = &Definition{ID: d.ID, Fields: map[string]DefinitionField{"value": {Type: d.Type.Name, Validations: d.Validations}}}
	}
	if m := data.Node.Metafield; m != nil {
		snapshot.Exists = true
		snapshot.ID = m.ID
		snapshot.Fields["value"] = Field{Type: m.Type, Value: m.Value, Digest: m.CompareDigest}
	}
	return snapshot, nil
}
func (a *Shopify) Write(ctx context.Context, s Store, op Operation, desired map[string]Field) (string, error) {
	type userError struct{ Code string }
	if op.Resource.Kind == "metafield" {
		f, ok := desired["value"]
		if !ok || len(desired) != 1 {
			return "", &WriteError{Message: "invalid metafield payload"}
		}
		var digest any
		if op.Before.Exists {
			digest = op.Before.Fields["value"].Digest
			if digest == "" {
				return "", &WriteError{Message: "compareDigest required"}
			}
		}
		// One item per mutation: below both the 25-item and 10 MB API limits.
		vars := map[string]any{"metafields": []any{map[string]any{"ownerId": op.Resource.OwnerID, "namespace": op.Resource.Namespace, "key": op.Resource.Key, "type": f.Type, "value": f.Value, "compareDigest": digest}}}
		var data struct {
			MetafieldsSet *struct {
				Metafields []struct{ ID string }
				UserErrors []userError
			}
		}
		if err := a.request(ctx, s, "SetMetafield", vars, true, &data); err != nil {
			return "", err
		}
		if data.MetafieldsSet == nil {
			return "", &WriteError{Unknown: true, Message: "missing mutation payload"}
		}
		if len(data.MetafieldsSet.UserErrors) > 0 {
			return "", &WriteError{Message: "metafieldsSet rejected the request; replan required"}
		}
		if len(data.MetafieldsSet.Metafields) != 1 || data.MetafieldsSet.Metafields[0].ID == "" {
			return "", &WriteError{Unknown: true, Message: "missing mutation result"}
		}
		return data.MetafieldsSet.Metafields[0].ID, nil
	}
	if op.Resource.Kind != "metaobject" {
		return "", &WriteError{Message: "unsupported mutation"}
	}
	keys := make([]string, 0, len(desired))
	for k := range desired {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	fields := []map[string]string{}
	for _, k := range keys {
		fields = append(fields, map[string]string{"key": k, "value": desired[k].Value})
	}
	patch := map[string]any{"fields": fields}
	if !op.Before.Exists && op.Before.Definition != nil && op.Before.Definition.Publishable {
		patch["capabilities"] = map[string]any{"publishable": map[string]string{"status": "DRAFT"}}
	}
	vars := map[string]any{"handle": map[string]string{"type": op.Resource.Type, "handle": op.Resource.Handle}, "metaobject": patch}
	var data struct {
		MetaobjectUpsert *struct {
			Metaobject *struct{ ID string }
			UserErrors []userError
		}
	}
	if err := a.request(ctx, s, "UpsertMetaobject", vars, true, &data); err != nil {
		return "", err
	}
	if data.MetaobjectUpsert == nil {
		return "", &WriteError{Unknown: true, Message: "missing mutation payload"}
	}
	if len(data.MetaobjectUpsert.UserErrors) > 0 {
		return "", &WriteError{Message: "metaobjectUpsert rejected the request; replan required"}
	}
	if data.MetaobjectUpsert.Metaobject == nil || !validGID("metaobject", data.MetaobjectUpsert.Metaobject.ID) {
		return "", &WriteError{Unknown: true, Message: "missing mutation result"}
	}
	return data.MetaobjectUpsert.Metaobject.ID, nil
}
