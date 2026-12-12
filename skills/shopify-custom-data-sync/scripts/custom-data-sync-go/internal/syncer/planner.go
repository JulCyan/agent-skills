package syncer

import (
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"regexp"
	"sort"
	"strings"
	"time"
)

func BuildPlan(ctx context.Context, cfg Config, in Input, a Adapter, o PlanOptions) (Plan, error) {
	p := Plan{SchemaVersion: 1, CreatedAt: time.Now().UTC().Format(time.RFC3339Nano), Executable: !o.Offline, ConfigPath: o.ConfigPath, Parallel: o.Parallel, RequireCAS: o.RequireCAS, OnMissing: o.OnMissing}
	stores, err := SelectStores(cfg, o.Stores)
	if err != nil {
		return p, err
	}
	if in.SchemaVersion != 1 || o.Parallel < 1 || o.Parallel > 64 || (o.OnMissing != "error" && o.OnMissing != "create") {
		return p, fmt.Errorf("invalid input version or planning options")
	}
	if err = validateInput(in, o); err != nil {
		return p, err
	}
	for _, s := range stores {
		if err = ctx.Err(); err != nil {
			return p, err
		}
		identity, identityErr := a.Identity(ctx, s)
		if identityErr != nil {
			p.Blockers = append(p.Blockers, s.ID+": identity unavailable")
			continue
		}
		if identity.Domain != s.ShopifyStore+".myshopify.com" || identity.ShopID == "" || identity.AppID == "" || identity.InstallationID == "" {
			p.Blockers = append(p.Blockers, s.ID+": identity mismatch")
			continue
		}
		sort.Strings(identity.Scopes)
		p.Bindings = append(p.Bindings, Binding{Store: s, Identity: identity})
		for _, entry := range in.Metaobjects {
			op, err := planObject(ctx, cfg, s, entry, a, &p)
			if err == nil {
				err = prepareOperation(&op, o, identity)
			}
			if err != nil {
				p.Blockers = append(p.Blockers, s.ID+"/"+entry.ID+": "+err.Error())
				continue
			}
			p.Operations = append(p.Operations, op)
		}
		for _, entry := range in.Metafields {
			op, err := planField(ctx, cfg, s, entry, a, &p)
			if err == nil {
				err = prepareOperation(&op, o, identity)
			}
			if err != nil {
				p.Blockers = append(p.Blockers, s.ID+"/"+entry.ID+": "+err.Error())
				continue
			}
			p.Operations = append(p.Operations, op)
		}
		if o.Recipe != "" {
			for _, entry := range in.Recipe {
				if entry.Channel != o.Channel || !selectedPlatform(o.Platform, entry.Platform) {
					continue
				}
				owner, err := a.Resolve(ctx, s, entry.Owner)
				if err != nil {
					p.Blockers = append(p.Blockers, s.ID+"/"+entry.ID+": owner unavailable")
					continue
				}
				r := Resource{Kind: "metafield", OwnerID: owner.ID, OwnerKind: owner.Kind, Namespace: entry.Namespace, Key: entry.Key}
				before, err := a.Read(ctx, s, r)
				if err != nil {
					p.Blockers = append(p.Blockers, s.ID+"/"+entry.ID+": read failed")
					continue
				}
				current, ok := before.Fields["value"]
				if !before.Exists || !ok {
					p.Blockers = append(p.Blockers, s.ID+"/"+entry.ID+": recipe field missing")
					continue
				}
				next, err := replaceVersion(current.Value, entry, o.Version)
				if err != nil {
					p.Blockers = append(p.Blockers, s.ID+"/"+entry.ID+": "+err.Error())
					continue
				}
				raw, err := json.Marshal(next)
				if err != nil {
					return p, err
				}
				entryType := entry.Type
				if entryType == "" {
					entryType = current.Type
				}
				wire, err := EncodeValue(entryType, raw)
				if err != nil {
					p.Blockers = append(p.Blockers, s.ID+"/"+entry.ID+": invalid recipe value")
					continue
				}
				op := Operation{ID: s.ID + "/" + entry.ID, StoreID: s.ID, Resource: r, Before: before, Desired: map[string]Field{"value": {Type: entryType, Value: wire}}}
				if err = prepareOperation(&op, o, identity); err != nil {
					p.Blockers = append(p.Blockers, op.ID+": "+err.Error())
					continue
				}
				p.Operations = append(p.Operations, op)
			}
		}
	}
	// Full source reads are shared during planning. Persist only the requested keys,
	// including when several entries copy different fields from the same object.
	for i := range p.Sources {
		src := &p.Sources[i]
		if src.Resource.Kind != "metaobject" {
			continue
		}
		fields := map[string]Field{}
		for _, entry := range in.Metaobjects {
			from := entry.From
			if from == nil || from.Store != src.StoreID || from.Type != src.Resource.Type || from.Handle != src.Resource.Handle {
				continue
			}
			for _, key := range entry.FieldKeys {
				if field, ok := src.Snapshot.Fields[key]; ok {
					fields[key] = field
				}
			}
		}
		src.Snapshot.Fields = fields
		src.Snapshot.Definition = nil
	}
	if err = resolvePlanReferences(ctx, &p, cfg, in, a); err != nil {
		p.Blockers = append(p.Blockers, err.Error())
	}
	if err = orderOperations(&p); err != nil {
		p.Blockers = append(p.Blockers, err.Error())
	}
	for _, op := range p.Operations {
		if p.RequireCAS && op.Resource.Kind == "metaobject" && op.Action != "noop" {
			p.Blockers = append(p.Blockers, op.ID+": stable metaobject API cannot satisfy require-cas")
		}
	}
	if len(p.Blockers) == 0 {
		operations := map[string]Operation{}
		for _, op := range p.Operations {
			operations[op.ID] = op
		}
		for _, op := range p.Operations {
			if err = validateReferenceBindings(op, operations); err != nil {
				p.Blockers = append(p.Blockers, op.ID+": "+err.Error())
			}
		}
	}
	p.SHA = planHash(p)
	return p, nil
}
func validateInput(in Input, o PlanOptions) error {
	ids := map[string]bool{}
	check := func(id string) error {
		if !namePattern.MatchString(id) || ids[id] {
			return fmt.Errorf("invalid or duplicate record ID")
		}
		ids[id] = true
		return nil
	}
	if o.Recipe != "" {
		if o.Recipe != "software-version" || len(in.Recipe) == 0 || len(in.Metafields)+len(in.Metaobjects) > 0 || o.Channel == "" || o.Platform == "" || o.Version == "" {
			return fmt.Errorf("recipe requires exclusive recipe input, channel, platform and version")
		}
		platforms := map[string]bool{}
		for _, f := range in.Recipe {
			if err := check(f.ID); err != nil {
				return err
			}
			if !merchantName(f.Namespace) || !namePattern.MatchString(f.Key) {
				return fmt.Errorf("invalid recipe field")
			}
			if f.Channel == o.Channel {
				platforms[f.Platform] = true
			}
		}
		if len(platforms) == 0 {
			return fmt.Errorf("unknown recipe channel")
		}
		if o.Platform != "all" {
			seen := map[string]bool{}
			for _, v := range strings.Split(o.Platform, ",") {
				if !platforms[v] || seen[v] {
					return fmt.Errorf("unknown or duplicate recipe platform")
				}
				seen[v] = true
			}
		}
		return nil
	}
	if len(in.Recipe) > 0 || o.Channel != "" || o.Platform != "" || o.Version != "" || len(in.Metafields)+len(in.Metaobjects) == 0 {
		return fmt.Errorf("input must contain data records, or an explicitly selected recipe")
	}
	for _, f := range in.Metafields {
		if err := check(f.ID); err != nil {
			return err
		}
		if !merchantName(f.Namespace) || !namePattern.MatchString(f.Key) || !supportedType(f.Type) {
			return fmt.Errorf("invalid metafield name or unsupported type")
		}
		if (len(f.Value) > 0) == (f.From != nil) {
			return fmt.Errorf("metafield requires exactly one value or from")
		}
	}
	for _, m := range in.Metaobjects {
		if err := check(m.ID); err != nil {
			return err
		}
		if !merchantName(m.Type) || !namePattern.MatchString(m.Handle) {
			return fmt.Errorf("invalid merchant metaobject locator")
		}
		if (len(m.Fields) > 0) == (m.From != nil) {
			return fmt.Errorf("metaobject requires fields or from exclusively")
		}
		if m.From != nil && len(m.FieldKeys) == 0 {
			return fmt.Errorf("source metaobject requires fieldKeys")
		}
		if m.From == nil && (len(m.FieldKeys) > 0 || len(m.FieldMap) > 0) {
			return fmt.Errorf("fieldKeys/fieldMap require from")
		}
		for key, f := range m.Fields {
			if !namePattern.MatchString(key) || !supportedType(f.Type) || len(f.Value) == 0 {
				return fmt.Errorf("invalid metaobject field")
			}
		}
	}
	return nil
}
func selectedPlatform(selector, platform string) bool {
	if selector == "all" {
		return true
	}
	for _, v := range strings.Split(selector, ",") {
		if v == platform {
			return true
		}
	}
	return false
}
func replaceVersion(raw string, r RecipeField, version string) (string, error) {
	if len(r.VersionPattern) > 4096 || len(r.FilenamePattern) > 4096 {
		return "", fmt.Errorf("recipe regex too large")
	}
	check, err := regexp.Compile(r.VersionPattern)
	if err != nil {
		return "", fmt.Errorf("invalid version pattern")
	}
	match := check.FindStringIndex(version)
	if len(match) != 2 || match[0] != 0 || match[1] != len(version) {
		return "", fmt.Errorf("version does not match recipe")
	}
	pattern, err := regexp.Compile(r.FilenamePattern)
	if err != nil {
		return "", fmt.Errorf("invalid filename pattern")
	}
	capture := pattern.SubexpIndex("version")
	if capture < 1 {
		return "", fmt.Errorf("filename pattern requires named version group")
	}
	u, err := url.Parse(raw)
	if err != nil || u.Host == "" || u.User != nil || (u.Scheme != "http" && u.Scheme != "https") {
		return "", fmt.Errorf("recipe value is not an HTTP(S) URL")
	}
	escaped := u.EscapedPath()
	last := strings.LastIndex(escaped, "/")
	file, err := url.PathUnescape(escaped[last+1:])
	if err != nil {
		return "", err
	}
	indexes := pattern.FindStringSubmatchIndex(file)
	if len(indexes) < 2*(capture+1) || indexes[0] != 0 || indexes[1] != len(file) || indexes[2*capture] < 0 {
		return "", fmt.Errorf("filename does not match recipe")
	}
	next := file[:indexes[2*capture]] + version + file[indexes[2*capture+1]:]
	u.RawPath = escaped[:last+1] + url.PathEscape(next)
	u.Path, err = url.PathUnescape(u.RawPath)
	if err != nil {
		return "", err
	}
	return u.String(), nil
}
func planField(ctx context.Context, cfg Config, s Store, f MetafieldInput, a Adapter, p *Plan) (Operation, error) {
	op := Operation{ID: s.ID + "/" + f.ID, StoreID: s.ID, Desired: map[string]Field{}, References: map[string][]Reference{}}
	owner, err := a.Resolve(ctx, s, f.Owner)
	if err != nil {
		return op, fmt.Errorf("owner unavailable")
	}
	op.Resource = Resource{Kind: "metafield", OwnerID: owner.ID, OwnerKind: owner.Kind, Namespace: f.Namespace, Key: f.Key}
	op.Before, err = a.Read(ctx, s, op.Resource)
	if err != nil {
		return op, fmt.Errorf("target read failed")
	}
	value := InputValue{Type: f.Type, Value: f.Value}
	if f.From != nil {
		sourceStore, err := storeByID(cfg, f.From.Store)
		if err != nil {
			return op, err
		}
		if !merchantName(f.From.Namespace) || !namePattern.MatchString(f.From.Key) {
			return op, fmt.Errorf("invalid source field")
		}
		sourceOwner, err := a.Resolve(ctx, sourceStore, f.From.Owner)
		if err != nil {
			return op, fmt.Errorf("source owner unavailable")
		}
		sourceResource := Resource{Kind: "metafield", OwnerID: sourceOwner.ID, OwnerKind: sourceOwner.Kind, Namespace: f.From.Namespace, Key: f.From.Key}
		if sourceStore.ShopifyStore == s.ShopifyStore && equal(sourceResource, op.Resource) {
			return op, fmt.Errorf("source equals target")
		}
		snapshot, err := readSource(ctx, p, a, sourceStore, sourceResource)
		if err != nil {
			return op, fmt.Errorf("source read failed")
		}
		field, ok := snapshot.Fields["value"]
		if !snapshot.Exists || !ok || field.Type != f.Type {
			return op, fmt.Errorf("source field missing or type mismatch")
		}
		value, err = sourceValue(ctx, sourceStore, field, a)
		if err != nil {
			return op, err
		}
	}
	return op, setDesired(&op, "value", value)
}
func planObject(ctx context.Context, cfg Config, s Store, m MetaobjectInput, a Adapter, p *Plan) (Operation, error) {
	op := Operation{ID: s.ID + "/" + m.ID, StoreID: s.ID, Desired: map[string]Field{}, References: map[string][]Reference{}}
	locator, err := locatorFor(Locator{Kind: "metaobject", Type: m.Type, Handle: m.Handle, ByStore: m.ByStore}, s.ID)
	if err != nil || locator.GID != "" {
		return op, fmt.Errorf("metaobject target needs type and handle")
	}
	op.Resource = Resource{Kind: "metaobject", Type: locator.Type, Handle: locator.Handle}
	op.Before, err = a.Read(ctx, s, op.Resource)
	if err != nil {
		return op, fmt.Errorf("target object read failed")
	}
	if m.From == nil {
		for key, value := range m.Fields {
			if err = setDesired(&op, key, value); err != nil {
				return op, err
			}
		}
		return op, nil
	}
	sourceStore, err := storeByID(cfg, m.From.Store)
	if err != nil {
		return op, err
	}
	if !merchantName(m.From.Type) || !namePattern.MatchString(m.From.Handle) {
		return op, fmt.Errorf("invalid source object")
	}
	sourceResource := Resource{Kind: "metaobject", Type: m.From.Type, Handle: m.From.Handle}
	if sourceStore.ShopifyStore == s.ShopifyStore && equal(sourceResource, op.Resource) {
		return op, fmt.Errorf("source equals target")
	}
	snapshot, err := readSource(ctx, p, a, sourceStore, sourceResource)
	if err != nil || !snapshot.Exists {
		return op, fmt.Errorf("source object unavailable")
	}
	for _, key := range m.FieldKeys {
		targetKey := key
		if mapped, ok := m.FieldMap[key]; ok {
			targetKey = mapped
		}
		if !namePattern.MatchString(targetKey) {
			return op, fmt.Errorf("invalid mapped field key")
		}
		if _, ok := op.Desired[targetKey]; ok {
			return op, fmt.Errorf("duplicate source field mapping")
		}
		field, ok := snapshot.Fields[key]
		if !ok {
			return op, fmt.Errorf("selected source field missing")
		}
		value, err := sourceValue(ctx, sourceStore, field, a)
		if err != nil {
			return op, err
		}
		if err = setDesired(&op, targetKey, value); err != nil {
			return op, err
		}
	}
	return op, nil
}
func sourceValue(ctx context.Context, s Store, f Field, a Adapter) (InputValue, error) {
	if !isReference(f.Type) {
		raw, err := wireRaw(f)
		return InputValue{Type: f.Type, Value: raw}, err
	}
	ids := []string{f.Value}
	if strings.HasPrefix(f.Type, "list.") {
		if err := Decode([]byte(f.Value), &ids); err != nil {
			return InputValue{}, err
		}
	}
	locators := []Locator{}
	for _, id := range ids {
		resolved, err := a.Resolve(ctx, s, Locator{Kind: referenceKind(f.Type), GID: id, Store: s.ID})
		if err != nil {
			return InputValue{}, fmt.Errorf("source reference unavailable")
		}
		locator := Locator{Kind: resolved.Kind, Handle: resolved.Handle, Type: resolved.Type}
		if locator.Kind == "variant" {
			locator.GID = id
			locator.Store = s.ID
		}
		locators = append(locators, locator)
	}
	var value any = locators
	if !strings.HasPrefix(f.Type, "list.") {
		value = locators[0]
	}
	raw, err := json.Marshal(value)
	return InputValue{Type: f.Type, Value: raw}, err
}

func readSource(ctx context.Context, p *Plan, a Adapter, s Store, r Resource) (Snapshot, error) {
	for _, source := range p.Sources {
		if source.StoreID == s.ID && equal(source.Resource, r) {
			return source.Snapshot, nil
		}
	}
	i, err := a.Identity(ctx, s)
	if err != nil || i.Domain != s.ShopifyStore+".myshopify.com" || !validGID("shop", i.ShopID) || i.AppID == "" || i.InstallationID == "" {
		return Snapshot{}, fmt.Errorf("source identity unavailable or mismatched")
	}
	snapshot, err := a.Read(ctx, s, r)
	if err != nil {
		return Snapshot{}, err
	}
	sort.Strings(i.Scopes)
	p.Sources = append(p.Sources, SourceEvidence{StoreID: s.ID, Identity: i, Resource: r, Snapshot: snapshot, ReadAt: time.Now().UTC().Format(time.RFC3339Nano)})
	return snapshot, nil
}

// Reference locators are temporarily encoded as JSON; only target IDs or explicit
// dependency references survive into the executable plan.
func setDesired(op *Operation, key string, value InputValue) error {
	if !supportedType(value.Type) {
		return fmt.Errorf("unsupported field type")
	}
	field := Field{Type: value.Type}
	if isReference(value.Type) {
		var parsed any
		if err := Decode(value.Value, &parsed); err != nil || parsed == nil {
			return fmt.Errorf("invalid reference value")
		}
		field.Value = string(value.Value)
	} else {
		wire, err := EncodeValue(value.Type, value.Value)
		if err != nil {
			return err
		}
		field.Value = wire
	}
	op.Desired[key] = field
	return nil
}
func prepareOperation(op *Operation, o PlanOptions, identity Identity) error {
	if !op.Before.Exists && o.OnMissing != "create" {
		return fmt.Errorf("target missing; creation requires on-missing=create")
	}
	if len(op.Desired) == 0 {
		return fmt.Errorf("no selected fields")
	}
	requiredScope := ""
	if op.Resource.Kind == "metaobject" {
		requiredScope = "write_metaobjects"
	} else {
		switch op.Resource.OwnerKind {
		case "product", "variant", "collection":
			requiredScope = "write_products"
		case "page":
			requiredScope = "write_content"
		}
	}
	if requiredScope != "" {
		found := false
		for _, scope := range identity.Scopes {
			if scope == requiredScope || (op.Resource.OwnerKind == "page" && scope == "write_online_store_pages") {
				found = true
			}
		}
		if !found {
			return fmt.Errorf("missing required write scope %s", requiredScope)
		}
	}
	if (!op.Before.Exists || op.Resource.Kind == "metaobject") && op.Before.Definition == nil {
		return fmt.Errorf("compatible definition required")
	}
	for key, field := range op.Desired {
		if existing, ok := op.Before.Fields[key]; ok && existing.Type != field.Type {
			return fmt.Errorf("cannot change existing field type")
		}
		if op.Before.Definition != nil {
			definition, ok := op.Before.Definition.Fields[key]
			if !ok {
				return fmt.Errorf("field missing from definition")
			}
			if isReference(field.Type) {
				if definition.Type != field.Type {
					return fmt.Errorf("reference type mismatch")
				}
				for _, v := range definition.Validations {
					if v.Name != "metaobject_definition_id" && v.Name != "list.min" && v.Name != "list.max" {
						return fmt.Errorf("unsupported reference validation %s", v.Name)
					}
				}
			} else if err := validateField(field, definition); err != nil {
				return err
			}
		}
	}
	if !op.Before.Exists && op.Before.Definition != nil {
		for key, def := range op.Before.Definition.Fields {
			if def.Required {
				if _, ok := op.Desired[key]; !ok {
					return fmt.Errorf("required field %s missing", key)
				}
			}
		}
	}
	op.Guard = "compareDigest"
	if op.Resource.Kind == "metaobject" {
		op.Guard = "read-check-readback"
	}
	op.Action = "update"
	if !op.Before.Exists {
		op.Action = "create"
	} else if matchesDesired(*op, op.Before, op.Desired, false) {
		op.Action = "noop"
	}
	if op.Action != "noop" && op.Resource.Kind == "metafield" && op.Before.Exists && op.Before.Fields["value"].Digest == "" {
		return fmt.Errorf("compareDigest missing")
	}
	return nil
}

func validateReferenceBindings(op Operation, operations map[string]Operation) error {
	for key, refs := range op.References {
		field := op.Desired[key]
		if !strings.HasPrefix(field.Type, "list.") && len(refs) != 1 {
			return fmt.Errorf("single reference requires exactly one binding")
		}
		if op.Before.Definition == nil {
			continue
		}
		def := op.Before.Definition.Fields[key]
		if def.Required && len(refs) == 0 {
			return fmt.Errorf("required reference cannot be empty")
		}
		for _, validation := range def.Validations {
			switch validation.Name {
			case "metaobject_definition_id":
				for _, ref := range refs {
					definitionID := ref.Resolved.DefinitionID
					if ref.OperationID != "" {
						dependent, ok := operations[ref.OperationID]
						if !ok || dependent.Before.Definition == nil {
							return fmt.Errorf("reference definition unavailable")
						}
						definitionID = dependent.Before.Definition.ID
					}
					if definitionID != validation.Value {
						return fmt.Errorf("reference definition constraint mismatch")
					}
				}
			case "list.min", "list.max":
				raw, err := json.Marshal(make([]string, len(refs)))
				if err != nil {
					return err
				}
				if err = validateField(Field{Type: field.Type, Value: string(raw)}, DefinitionField{Type: field.Type, Validations: []Validation{validation}}); err != nil {
					return err
				}
			default:
				return fmt.Errorf("unsupported reference validation")
			}
		}
	}
	return nil
}
func matchesDesired(op Operation, snapshot Snapshot, desired map[string]Field, preserve bool) bool {
	if !snapshot.Exists {
		return false
	}
	for key, want := range desired {
		got, ok := snapshot.Fields[key]
		if !ok || got.Type != want.Type {
			return false
		}
		normalized, err := canonicalField(got)
		if err != nil || normalized.Value != want.Value {
			return false
		}
	}
	if preserve && op.Resource.Kind == "metaobject" {
		if op.Before.Exists {
			if snapshot.ID != op.Before.ID || snapshot.Status != op.Before.Status || !equal(snapshot.Definition, op.Before.Definition) {
				return false
			}
			for key, old := range op.Before.Fields {
				if _, selected := desired[key]; !selected {
					current, ok := snapshot.Fields[key]
					if !ok || current.Type != old.Type || current.Value != old.Value {
						return false
					}
				}
			}
			for key := range snapshot.Fields {
				if _, selected := desired[key]; !selected {
					if _, existed := op.Before.Fields[key]; !existed {
						return false
					}
				}
			}
		} else if op.Before.Definition != nil && op.Before.Definition.Publishable && snapshot.Status != "DRAFT" {
			return false
		}
	}
	return true
}
func resolvePlanReferences(ctx context.Context, p *Plan, cfg Config, in Input, a Adapter) error {
	operations := map[string]*Operation{}
	for i := range p.Operations {
		operations[p.Operations[i].ID] = &p.Operations[i]
	}
	for i := range p.Operations {
		op := &p.Operations[i]
		s, err := storeByID(cfg, op.StoreID)
		if err != nil {
			return err
		}
		for key, f := range op.Desired {
			if !isReference(f.Type) {
				continue
			}
			raws := []json.RawMessage{json.RawMessage(f.Value)}
			if strings.HasPrefix(f.Type, "list.") {
				if err = Decode([]byte(f.Value), &raws); err != nil {
					return fmt.Errorf("reference list must contain locators")
				}
			}
			refs := []Reference{}
			for _, raw := range raws {
				var ref struct {
					Ref string `json:"ref,omitempty"`
					Locator
				}
				if err = Decode(raw, &ref); err != nil {
					return fmt.Errorf("references require logical locators, not copied IDs")
				}
				var target Resolved
				var reference Reference
				if ref.Ref != "" {
					if ref.Kind != "" || ref.GID != "" || ref.Handle != "" || len(ref.ByStore) > 0 {
						return fmt.Errorf("ref and locator are mutually exclusive")
					}
					dependent, ok := operations[s.ID+"/"+ref.Ref]
					if !ok || dependent.Resource.Kind != "metaobject" || referenceKind(f.Type) != "metaobject" {
						return fmt.Errorf("missing or incompatible reference operation")
					}
					target = Resolved{ID: dependent.Before.ID, Kind: "metaobject", Type: dependent.Resource.Type, Handle: dependent.Resource.Handle}
					if dependent.Before.Definition != nil {
						target.DefinitionID = dependent.Before.Definition.ID
					}
					reference.OperationID = dependent.ID
					op.DependsOn = appendUnique(op.DependsOn, dependent.ID)
				} else {
					locator := ref.Locator
					if mapped, ok := in.ReferenceMap[locator.GID]; ok && locator.GID != "" {
						locator = mapped
					}
					locator, err = locatorFor(locator, s.ID)
					if err != nil || locator.Kind != referenceKind(f.Type) {
						return fmt.Errorf("reference locator kind mismatch")
					}
					target, err = a.Resolve(ctx, s, locator)
					if err != nil || target.Kind != referenceKind(f.Type) || !validGID(target.Kind, target.ID) {
						return fmt.Errorf("reference target cannot be uniquely resolved")
					}
					reference.Resolved = target
				}
				if op.Before.Definition != nil {
					for _, v := range op.Before.Definition.Fields[key].Validations {
						if v.Name == "metaobject_definition_id" && v.Value != target.DefinitionID {
							return fmt.Errorf("reference definition constraint mismatch")
						}
					}
				}
				refs = append(refs, reference)
			}
			op.References[key] = refs
			f.Value = ""
			op.Desired[key] = f
			if op.Before.Definition != nil {
				for _, v := range op.Before.Definition.Fields[key].Validations {
					if v.Name == "list.min" || v.Name == "list.max" {
						b, _ := json.Marshal(make([]string, len(refs)))
						if err = validateField(Field{Type: f.Type, Value: string(b)}, DefinitionField{Type: f.Type, Validations: []Validation{v}}); err != nil {
							return err
						}
					}
				}
			}
		}
		snapshots := map[string]Snapshot{}
		for id, dep := range operations {
			snapshots[id] = dep.Before
		}
		desired, err := materialize(*op, snapshots)
		if err == nil && matchesDesired(*op, op.Before, desired, false) {
			op.Action = "noop"
		}
		sort.Strings(op.DependsOn)
	}
	return nil
}
func appendUnique(values []string, v string) []string {
	for _, old := range values {
		if old == v {
			return values
		}
	}
	return append(values, v)
}
func materialize(op Operation, states map[string]Snapshot) (map[string]Field, error) {
	desired := map[string]Field{}
	for k, f := range op.Desired {
		desired[k] = f
	}
	for key, refs := range op.References {
		ids := []string{}
		for _, ref := range refs {
			id := ref.Resolved.ID
			if ref.OperationID != "" {
				s, ok := states[ref.OperationID]
				if !ok || !s.Exists || s.ID == "" {
					return nil, fmt.Errorf("reference dependency not verified")
				}
				id = s.ID
			}
			if !validGID(referenceKind(op.Desired[key].Type), id) {
				return nil, fmt.Errorf("invalid target reference ID")
			}
			ids = append(ids, id)
		}
		field := desired[key]
		if strings.HasPrefix(field.Type, "list.") {
			raw, err := json.Marshal(ids)
			if err != nil {
				return nil, err
			}
			field.Value = string(raw)
		} else {
			if len(ids) != 1 {
				return nil, fmt.Errorf("single reference requires exactly one locator")
			}
			field.Value = ids[0]
		}
		desired[key] = field
	}
	return desired, nil
}
func orderOperations(p *Plan) error {
	byID := map[string]Operation{}
	targets := map[string]bool{}
	for _, op := range p.Operations {
		if _, ok := byID[op.ID]; ok {
			return fmt.Errorf("duplicate operation")
		}
		target := op.StoreID + hash(op.Resource)
		if targets[target] {
			return fmt.Errorf("duplicate resolved target")
		}
		targets[target] = true
		byID[op.ID] = op
	}
	visiting := map[string]bool{}
	done := map[string]bool{}
	ordered := []Operation{}
	var visit func(string) error
	visit = func(id string) error {
		if done[id] {
			return nil
		}
		if visiting[id] {
			return fmt.Errorf("cyclic reference dependency")
		}
		op, ok := byID[id]
		if !ok {
			return fmt.Errorf("missing dependency")
		}
		visiting[id] = true
		for _, dep := range op.DependsOn {
			if byID[dep].StoreID != op.StoreID {
				return fmt.Errorf("dependency crosses target store")
			}
			if err := visit(dep); err != nil {
				return err
			}
		}
		done[id] = true
		visiting[id] = false
		ordered = append(ordered, op)
		return nil
	}
	for _, op := range p.Operations {
		if err := visit(op.ID); err != nil {
			return err
		}
	}
	p.Operations = ordered
	return nil
}
func planHash(p Plan) string { p.SHA = ""; return hash(p) }
