package syncer

import (
	"context"
	"encoding/json"
)

const APIVersion = "2026-10"

type Auth struct {
	AccessTokenEnv string `json:"accessTokenEnv"`
}
type Store struct {
	ID           string `json:"id"`
	ShopifyStore string `json:"shopifyStore"`
	Enabled      bool   `json:"enabled"`
	APIVersion   string `json:"apiVersion"`
	Auth         Auth   `json:"auth"`
}
type Config struct {
	SchemaVersion int     `json:"schemaVersion"`
	Stores        []Store `json:"stores"`
}
type Locator struct {
	Kind    string             `json:"kind"`
	Handle  string             `json:"handle,omitempty"`
	Type    string             `json:"type,omitempty"`
	GID     string             `json:"gid,omitempty"`
	Store   string             `json:"store,omitempty"`
	ByStore map[string]Locator `json:"byStore,omitempty"`
}
type InputValue struct {
	Type  string          `json:"type"`
	Value json.RawMessage `json:"value"`
}
type Source struct {
	Store     string  `json:"store"`
	Owner     Locator `json:"owner,omitempty"`
	Namespace string  `json:"namespace,omitempty"`
	Key       string  `json:"key,omitempty"`
	Type      string  `json:"type,omitempty"`
	Handle    string  `json:"handle,omitempty"`
}
type MetafieldInput struct {
	ID        string          `json:"id"`
	Owner     Locator         `json:"owner"`
	Namespace string          `json:"namespace"`
	Key       string          `json:"key"`
	Type      string          `json:"type"`
	Value     json.RawMessage `json:"value,omitempty"`
	From      *Source         `json:"from,omitempty"`
}
type MetaobjectInput struct {
	ID        string                `json:"id"`
	Type      string                `json:"type"`
	Handle    string                `json:"handle"`
	ByStore   map[string]Locator    `json:"byStore,omitempty"`
	Fields    map[string]InputValue `json:"fields,omitempty"`
	From      *Source               `json:"from,omitempty"`
	FieldKeys []string              `json:"fieldKeys,omitempty"`
	FieldMap  map[string]string     `json:"fieldMap,omitempty"`
}
type RecipeField struct {
	ID              string  `json:"id"`
	Channel         string  `json:"channel"`
	Platform        string  `json:"platform"`
	Owner           Locator `json:"owner"`
	Namespace       string  `json:"namespace"`
	Key             string  `json:"key"`
	Type            string  `json:"type"`
	VersionPattern  string  `json:"versionPattern"`
	FilenamePattern string  `json:"filenamePattern"`
}
type Input struct {
	SchemaVersion int                `json:"schemaVersion"`
	Metafields    []MetafieldInput   `json:"metafields,omitempty"`
	Metaobjects   []MetaobjectInput  `json:"metaobjects,omitempty"`
	Recipe        []RecipeField      `json:"recipe,omitempty"`
	ReferenceMap  map[string]Locator `json:"referenceMap,omitempty"`
}
type Identity struct {
	ShopID         string   `json:"shopId"`
	Domain         string   `json:"domain"`
	AppID          string   `json:"appId"`
	InstallationID string   `json:"installationId"`
	Scopes         []string `json:"scopes"`
}
type Binding struct {
	Store    Store    `json:"store"`
	Identity Identity `json:"identity"`
}
type Resource struct {
	Kind      string `json:"kind"`
	OwnerID   string `json:"ownerId,omitempty"`
	OwnerKind string `json:"ownerKind,omitempty"`
	Namespace string `json:"namespace,omitempty"`
	Key       string `json:"key,omitempty"`
	Type      string `json:"type,omitempty"`
	Handle    string `json:"handle,omitempty"`
}
type Resolved struct {
	ID           string `json:"id"`
	Kind         string `json:"kind"`
	Type         string `json:"type,omitempty"`
	Handle       string `json:"handle,omitempty"`
	DefinitionID string `json:"definitionId,omitempty"`
}
type Validation struct {
	Name  string `json:"name"`
	Value string `json:"value"`
}
type DefinitionField struct {
	Type        string       `json:"type"`
	Required    bool         `json:"required"`
	Validations []Validation `json:"validations,omitempty"`
}
type Definition struct {
	ID          string                     `json:"id"`
	Type        string                     `json:"type,omitempty"`
	Fields      map[string]DefinitionField `json:"fields"`
	Publishable bool                       `json:"publishable"`
}
type Field struct {
	Type   string `json:"type"`
	Value  string `json:"value"`
	Digest string `json:"digest,omitempty"`
}
type Snapshot struct {
	Exists     bool             `json:"exists"`
	ID         string           `json:"id,omitempty"`
	Fields     map[string]Field `json:"fields"`
	Definition *Definition      `json:"definition,omitempty"`
	Status     string           `json:"status,omitempty"`
	UpdatedAt  string           `json:"updatedAt,omitempty"`
}
type Reference struct {
	OperationID string   `json:"operationId,omitempty"`
	Resolved    Resolved `json:"resolved,omitempty"`
}
type Operation struct {
	ID         string                 `json:"id"`
	StoreID    string                 `json:"storeId"`
	Resource   Resource               `json:"resource"`
	Before     Snapshot               `json:"before"`
	Desired    map[string]Field       `json:"desired"`
	References map[string][]Reference `json:"references,omitempty"`
	DependsOn  []string               `json:"dependsOn,omitempty"`
	Guard      string                 `json:"concurrencyGuard"`
	Action     string                 `json:"action"`
}
type SourceEvidence struct {
	StoreID  string   `json:"storeId"`
	Identity Identity `json:"identity"`
	Resource Resource `json:"resource"`
	Snapshot Snapshot `json:"snapshot"`
	ReadAt   string   `json:"readAt"`
}
type Plan struct {
	SchemaVersion int              `json:"schemaVersion"`
	SHA           string           `json:"sha256"`
	CreatedAt     string           `json:"createdAt"`
	Executable    bool             `json:"executable"`
	ConfigPath    string           `json:"configPath"`
	Bindings      []Binding        `json:"bindings"`
	Operations    []Operation      `json:"operations"`
	Sources       []SourceEvidence `json:"sources,omitempty"`
	Blockers      []string         `json:"blockers,omitempty"`
	Parallel      int              `json:"parallel"`
	RequireCAS    bool             `json:"requireCAS"`
	OnMissing     string           `json:"onMissing"`
	ParentSHA     string           `json:"parentSHA,omitempty"`
}
type Outcome struct {
	Status        string    `json:"status"`
	MutationID    string    `json:"mutationId,omitempty"`
	WriteAccepted bool      `json:"writeAccepted,omitempty"`
	After         *Snapshot `json:"after,omitempty"`
	Error         string    `json:"error,omitempty"`
}
type Receipt struct {
	SchemaVersion int                `json:"schemaVersion"`
	PlanSHA       string             `json:"planSHA"`
	SHA           string             `json:"sha256"`
	Status        string             `json:"status"`
	PreviewSHA    string             `json:"previewSHA,omitempty"`
	HasIntent     bool               `json:"hasIntent"`
	HasUnknown    bool               `json:"hasUnknown"`
	Operations    map[string]Outcome `json:"operations"`
}
type Result struct {
	SchemaVersion int                `json:"schemaVersion"`
	Command       string             `json:"command"`
	Status        string             `json:"status"`
	PlanSHA       string             `json:"planSHA,omitempty"`
	PlanPath      string             `json:"planPath,omitempty"`
	ReceiptPath   string             `json:"receiptPath,omitempty"`
	Counts        map[string]int     `json:"counts,omitempty"`
	Blockers      []string           `json:"blockers,omitempty"`
	HasUnknown    bool               `json:"hasUnknown,omitempty"`
	Error         string             `json:"error,omitempty"`
	NextAction    string             `json:"nextAction,omitempty"`
	Bindings      []Binding          `json:"bindings,omitempty"`
	Operations    []Operation        `json:"operations,omitempty"`
	Observations  map[string]string  `json:"observations,omitempty"`
	Outcomes      map[string]Outcome `json:"outcomes,omitempty"`
}
type Adapter interface {
	Identity(context.Context, Store) (Identity, error)
	Resolve(context.Context, Store, Locator) (Resolved, error)
	Read(context.Context, Store, Resource) (Snapshot, error)
	Write(context.Context, Store, Operation, map[string]Field) (string, error)
}
type WriteError struct {
	Unknown bool
	Message string
}

func (e *WriteError) Error() string { return e.Message }

type PlanOptions struct {
	Stores     string
	OnMissing  string
	Parallel   int
	RequireCAS bool
	Offline    bool
	ConfigPath string
	Recipe     string
	Channel    string
	Platform   string
	Version    string
}
