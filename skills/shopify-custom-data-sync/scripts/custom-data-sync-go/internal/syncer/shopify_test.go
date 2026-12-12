package syncer

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"testing"
)

type transportFunc func(*http.Request) (*http.Response, error)

func (f transportFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }
func httpAdapter(t *testing.T, fn func(string, map[string]json.RawMessage) (int, string, string, error)) *Shopify {
	t.Helper()
	return &Shopify{LookupEnv: func(name string) (string, bool) { return "synthetic-credential", true }, Client: &http.Client{Transport: transportFunc(func(r *http.Request) (*http.Response, error) {
		if r.URL.Scheme != "https" || r.URL.Host != "example-a.myshopify.com" || r.URL.Path != "/admin/api/2026-10/graphql.json" || r.Header.Get("X-Shopify-Access-Token") != "synthetic-credential" {
			t.Error("invalid request boundary")
		}
		var request struct {
			OperationName string
			Variables     map[string]json.RawMessage
		}
		if err := json.NewDecoder(r.Body).Decode(&request); err != nil {
			t.Fatal(err)
		}
		status, version, body, err := fn(request.OperationName, request.Variables)
		if err != nil {
			return nil, err
		}
		return &http.Response{StatusCode: status, Header: http.Header{"X-Shopify-Api-Version": []string{version}, "Location": []string{"https://untrusted.example.com"}}, Body: io.NopCloser(strings.NewReader(body)), Request: r}, nil
	})}}
}
func TestHTTPMutationBoundaries(t *testing.T) {
	s := fakeConfig().Stores[0]
	for _, tc := range []struct {
		name          string
		status        int
		version, body string
		transport     bool
		unknown       bool
	}{
		{"transport", 0, "", "", true, true},
		{"version", 200, "2027-01", `{"data":{}}`, false, true},
		{"malformed", 200, APIVersion, `not json`, false, true},
		{"server", 503, APIVersion, `{}`, false, true},
		{"graphql", 200, APIVersion, `{"errors":[{"message":"synthetic-credential"}]}`, false, true},
		{"throttle", 429, APIVersion, `{}`, false, false},
		{"redirect", 302, APIVersion, `{}`, false, false},
		{"userError", 200, APIVersion, `{"data":{"metafieldsSet":{"metafields":null,"userErrors":[{"code":"INVALID_VALUE","message":"synthetic-credential"}]}}}`, false, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			calls := 0
			a := httpAdapter(t, func(_ string, _ map[string]json.RawMessage) (int, string, string, error) {
				calls++
				if tc.transport {
					return 0, "", "", fmt.Errorf("synthetic-credential")
				}
				return tc.status, tc.version, tc.body, nil
			})
			_, err := a.Write(t.Context(), s, Operation{Resource: Resource{Kind: "metafield"}}, map[string]Field{"value": {Type: "single_line_text_field", Value: "test"}})
			var e *WriteError
			if !errors.As(err, &e) || e.Unknown != tc.unknown || calls != 1 || strings.Contains(err.Error(), "synthetic-credential") {
				t.Fatalf("classification/leak/retry: %v calls=%d", err, calls)
			}
		})
	}
}
func TestMetafieldCASAndMetaobjectPatchWire(t *testing.T) {
	s := fakeConfig().Stores[0]
	for _, exists := range []bool{false, true} {
		t.Run(fmt.Sprint(exists), func(t *testing.T) {
			a := httpAdapter(t, func(op string, v map[string]json.RawMessage) (int, string, string, error) {
				if op == "SetMetafield" {
					var fields []map[string]json.RawMessage
					if err := json.Unmarshal(v["metafields"], &fields); err != nil {
						t.Fatal(err)
					}
					want := `null`
					if exists {
						want = `"before-digest"`
					}
					if len(fields) != 1 || string(fields[0]["compareDigest"]) != want {
						t.Fatal("missing null/update CAS")
					}
					return 200, APIVersion, `{"data":{"metafieldsSet":{"metafields":[{"id":"gid://shopify/Metafield/1"}],"userErrors":[]}}}`, nil
				}
				if op != "UpsertMetaobject" {
					t.Fatalf("unexpected operation %s", op)
				}
				if _, ok := v["values"]; ok {
					t.Fatal("full replacement values argument sent")
				}
				var patch map[string]json.RawMessage
				if err := json.Unmarshal(v["metaobject"], &patch); err != nil {
					t.Fatal(err)
				}
				_, capabilities := patch["capabilities"]
				if capabilities == exists {
					t.Fatal("existing status mutated or create omitted DRAFT")
				}
				if !exists && !strings.Contains(string(patch["capabilities"]), "DRAFT") {
					t.Fatal("not DRAFT")
				}
				var fields []map[string]string
				if err := json.Unmarshal(patch["fields"], &fields); err != nil {
					t.Fatal(err)
				}
				if len(fields) != 1 || fields[0]["key"] != "answer" {
					t.Fatal("unselected field sent")
				}
				return 200, APIVersion, `{"data":{"metaobjectUpsert":{"metaobject":{"id":"gid://shopify/Metaobject/1"},"userErrors":[]}}}`, nil
			})
			before := Snapshot{Exists: exists, Fields: map[string]Field{"value": {Digest: "before-digest"}}, Definition: &Definition{Publishable: true}}
			if _, err := a.Write(t.Context(), s, Operation{Resource: Resource{Kind: "metafield"}, Before: before}, map[string]Field{"value": {Type: "url", Value: "https://example.com"}}); err != nil {
				t.Fatal(err)
			}
			if _, err := a.Write(t.Context(), s, Operation{Resource: Resource{Kind: "metaobject", Type: "faq", Handle: "shipping"}, Before: before}, map[string]Field{"answer": {Type: "single_line_text_field", Value: "two days"}}); err != nil {
				t.Fatal(err)
			}
		})
	}
}
func TestResolveRejectsWrongKindReservedAndAmbiguous(t *testing.T) {
	s := fakeConfig().Stores[0]
	for _, tc := range []struct {
		name    string
		locator Locator
		body    string
	}{
		{"wrong-gid", Locator{Kind: "product", GID: "gid://shopify/Page/1", Store: s.ID}, `{}`},
		{"override", Locator{Kind: "product", ByStore: map[string]Locator{s.ID: {Kind: "page", Handle: "mug"}}}, `{}`},
		{"server-kind", Locator{Kind: "product", Handle: "mug"}, `{"data":{"products":{"nodes":[{"id":"gid://shopify/Page/1","handle":"mug"}]}}}`},
		{"ambiguous", Locator{Kind: "product", Handle: "mug"}, `{"data":{"products":{"nodes":[{"id":"gid://shopify/Product/1","handle":"mug"},{"id":"gid://shopify/Product/2","handle":"mug"}]}}}`},
		{"reserved", Locator{Kind: "metaobject", GID: "gid://shopify/Metaobject/1", Store: s.ID}, `{"data":{"node":{"id":"gid://shopify/Metaobject/1","__typename":"Metaobject","type":"app--123--secret","handle":"item","definition":{"id":"gid://shopify/MetaobjectDefinition/1"}}}}`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			a := httpAdapter(t, func(string, map[string]json.RawMessage) (int, string, string, error) {
				return 200, APIVersion, tc.body, nil
			})
			if _, err := a.Resolve(t.Context(), s, tc.locator); err == nil {
				t.Fatal("unsafe locator accepted")
			}
		})
	}
}
func TestReadAdaptersAndIdentity(t *testing.T) {
	s := fakeConfig().Stores[0]
	a := httpAdapter(t, func(op string, v map[string]json.RawMessage) (int, string, string, error) {
		bodies := map[string]string{
			"Identity":       `{"data":{"shop":{"id":"gid://shopify/Shop/1","myshopifyDomain":"example-a.myshopify.com"},"currentAppInstallation":{"id":"gid://shopify/AppInstallation/1","app":{"id":"gid://shopify/App/1"},"accessScopes":[{"handle":"write_products"}]}}}`,
			"ReadMetafield":  `{"data":{"node":{"id":"gid://shopify/Product/1","__typename":"Product","metafield":{"id":"gid://shopify/Metafield/1","type":"number_integer","value":"9007199254740993","compareDigest":"digest"}},"metafieldDefinitions":{"nodes":[{"id":"gid://shopify/MetafieldDefinition/1","namespace":"custom","key":"quantity","type":{"name":"number_integer"},"validations":[]}]}}}`,
			"ReadMetaobject": `{"data":{"metaobjectByHandle":{"id":"gid://shopify/Metaobject/1","type":"faq","handle":"shipping","updatedAt":"2026-01-01T00:00:00Z","fields":[{"key":"answer","type":"single_line_text_field","value":""},{"key":"unset","type":"url","value":null}],"capabilities":{"publishable":{"status":"ACTIVE"}}},"metaobjectDefinitionByType":{"id":"gid://shopify/MetaobjectDefinition/1","type":"faq","fieldDefinitions":[{"key":"answer","required":true,"type":{"name":"single_line_text_field"},"validations":[]}],"capabilities":{"publishable":{"enabled":true}}}}}`,
		}
		body, ok := bodies[op]
		if !ok {
			t.Fatal("unexpected operation")
		}
		return 200, APIVersion, body, nil
	})
	if i, err := a.Identity(t.Context(), s); err != nil || len(i.Scopes) != 1 {
		t.Fatalf("identity %v", err)
	}
	m, err := a.Read(t.Context(), s, Resource{Kind: "metafield", OwnerID: "gid://shopify/Product/1", OwnerKind: "product", Namespace: "custom", Key: "quantity"})
	if err != nil || m.Fields["value"].Value != "9007199254740993" || m.Definition == nil {
		t.Fatalf("metafield %+v %v", m, err)
	}
	m, err = a.Read(t.Context(), s, Resource{Kind: "metaobject", Type: "faq", Handle: "shipping"})
	if err != nil || len(m.Fields) != 1 || m.Status != "ACTIVE" || !m.Definition.Publishable {
		t.Fatalf("metaobject %+v %v", m, err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err = a.Identity(ctx, s); err == nil {
		t.Fatal("cancel ignored")
	}
	a.LookupEnv = func(string) (string, bool) { return "", false }
	if _, err = a.Identity(t.Context(), s); err == nil || !strings.Contains(err.Error(), "NEEDS_SETUP") {
		t.Fatal("missing auth not detected")
	}
}
