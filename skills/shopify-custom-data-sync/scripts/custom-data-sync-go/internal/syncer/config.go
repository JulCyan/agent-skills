package syncer

import (
	"fmt"
	"os"
	"strings"
)

func LoadConfig(path string) (Config, error) {
	var cfg Config
	raw, err := os.ReadFile(path)
	if err != nil {
		return cfg, fmt.Errorf("read stores config: %w", err)
	}
	if err = Decode(raw, &cfg); err != nil {
		return cfg, err
	}
	return cfg, ValidateConfig(cfg)
}
func ValidateConfig(cfg Config) error {
	if cfg.SchemaVersion != 1 || len(cfg.Stores) == 0 {
		return fmt.Errorf("stores config schemaVersion must be 1 with stores")
	}
	ids := map[string]bool{}
	domains := map[string]bool{}
	for _, s := range cfg.Stores {
		if s.ID == "all" {
			return fmt.Errorf("store ID all is reserved for selecting every enabled store")
		}
		if !namePattern.MatchString(s.ID) || ids[s.ID] || !storePattern.MatchString(s.ShopifyStore) || domains[s.ShopifyStore] {
			return fmt.Errorf("invalid or duplicate store identity")
		}
		if s.APIVersion != APIVersion {
			return fmt.Errorf("unsupported API version; expected %s", APIVersion)
		}
		if !envPattern.MatchString(s.Auth.AccessTokenEnv) {
			return fmt.Errorf("auth requires an environment variable name")
		}
		ids[s.ID] = true
		domains[s.ShopifyStore] = true
	}
	return nil
}
func SelectStores(cfg Config, selector string) ([]Store, error) {
	if err := ValidateConfig(cfg); err != nil {
		return nil, err
	}
	if selector == "" {
		return nil, fmt.Errorf("stores must be explicit")
	}
	result := []Store{}
	seen := map[string]bool{}
	add := func(s Store) error {
		if !s.Enabled {
			return fmt.Errorf("store is disabled: %s", s.ID)
		}
		if seen[s.ID] {
			return fmt.Errorf("duplicate store: %s", s.ID)
		}
		seen[s.ID] = true
		result = append(result, s)
		return nil
	}
	if selector == "all" {
		for _, s := range cfg.Stores {
			if s.Enabled {
				if err := add(s); err != nil {
					return nil, err
				}
			}
		}
	} else {
		for _, id := range strings.Split(selector, ",") {
			found := false
			for _, s := range cfg.Stores {
				if s.ID == id {
					if err := add(s); err != nil {
						return nil, err
					}
					found = true
					break
				}
			}
			if !found {
				return nil, fmt.Errorf("unknown store ID")
			}
		}
	}
	if len(result) == 0 {
		return nil, fmt.Errorf("no enabled target stores")
	}
	return result, nil
}
func storeByID(cfg Config, id string) (Store, error) {
	for _, s := range cfg.Stores {
		if s.ID == id && s.Enabled {
			return s, nil
		}
	}
	return Store{}, fmt.Errorf("source or target store is not enabled: %s", id)
}
func locatorFor(l Locator, store string) (Locator, error) {
	if chosen, ok := l.ByStore[store]; ok {
		if chosen.Kind == "" {
			chosen.Kind = l.Kind
		}
		if chosen.Kind != l.Kind || len(chosen.ByStore) != 0 {
			return l, fmt.Errorf("store override cannot change resource kind or nest overrides")
		}
		l = chosen
	}
	l.ByStore = nil
	switch l.Kind {
	case "shop":
		if l.GID != "" || l.Handle != "" || l.Type != "" || l.Store != "" {
			return l, fmt.Errorf("shop locator does not accept selectors")
		}
		return l, nil
	case "product", "collection", "page", "variant", "metaobject":
	default:
		return l, fmt.Errorf("unsupported owner/reference kind")
	}
	if l.GID != "" {
		if l.Store != store || !validGID(l.Kind, l.GID) || l.Handle != "" {
			return l, fmt.Errorf("GID requires matching explicit store and no handle")
		}
		if l.Type != "" && (l.Kind != "metaobject" || !merchantName(l.Type)) {
			return l, fmt.Errorf("invalid resource type")
		}
		return l, nil
	}
	if l.Kind == "variant" || l.Store != "" || !namePattern.MatchString(l.Handle) {
		return l, fmt.Errorf("resource requires exact handle or per-store GID")
	}
	if l.Kind == "metaobject" && !merchantName(l.Type) {
		return l, fmt.Errorf("metaobject type must be merchant-owned")
	}
	if l.Kind != "metaobject" && l.Type != "" {
		return l, fmt.Errorf("type is only supported for metaobjects")
	}
	return l, nil
}

func validGID(kind, id string) bool {
	types := map[string]string{"shop": "Shop", "product": "Product", "variant": "ProductVariant", "collection": "Collection", "page": "Page", "metaobject": "Metaobject"}
	t, ok := types[kind]
	return ok && gidPattern.MatchString(id) && strings.HasPrefix(id, "gid://shopify/"+t+"/")
}
