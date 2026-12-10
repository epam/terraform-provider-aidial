package client

import (
	"context"
	"encoding/json"
)

// Router mirrors the part of DIAL Core's Router the provider manages (a
// preview API added in DIAL Core 0.51.0).
// Optional fields are pointers so that "not set" (nil, omitted from the
// request) stays distinct from an explicit empty value. Core replaces the whole
// document on PUT, so fields that are not modelled here (author, createdAt,
// updatedAt, ...) are dropped on
// save and ignored on read.
//
// Keys are camelCase, as in the OpenAPI document and as DIAL Core 0.50.1 returns
// them. Nested features and interfaces reuse the model types.
type Router struct {
	Name             string                    `json:"name,omitempty"`
	Description      *string                   `json:"description,omitempty"`
	DisplayName      *string                   `json:"displayName,omitempty"`
	DisplayVersion   *string                   `json:"displayVersion,omitempty"`
	IconURL          *string                   `json:"iconUrl,omitempty"`
	ForwardAuthToken *bool                     `json:"forwardAuthToken,omitempty"`
	AnalyticsSecured *bool                     `json:"analyticsSecured,omitempty"`
	MaxRetryAttempts *int64                    `json:"maxRetryAttempts,omitempty"`
	UserRoles        *[]string                 `json:"userRoles,omitempty"`
	DefaultHeaders   map[string]string         `json:"defaultHeaders,omitempty"`
	CatalogSchemaID  *string                   `json:"catalogSchemaId,omitempty"`
	Features         *ModelFeatures            `json:"features,omitempty"`
	Interfaces       map[string]ModelInterface `json:"interfaces,omitempty"`
	EditorURL        *string                   `json:"editorUrl,omitempty"`

	// Core accepts application_type_schema_id only together with
	// application_properties, and only for a schema it knows.
	ApplicationTypeSchemaID *string         `json:"applicationTypeSchemaId,omitempty"`
	ApplicationProperties   json.RawMessage `json:"applicationProperties,omitempty"`
	// ResourceDependencies are the resources the router asks DIAL Core to
	// grant at request time. Core accepts delegated links only.
	ResourceDependencies []ApplicationResourceDependency `json:"resourceDependencies,omitempty"`

	Mode     *string         `json:"mode,omitempty"`
	Decision *RouterDecision `json:"decision,omitempty"`

	Dependencies         *[]string `json:"dependencies,omitempty"`
	DescriptionKeywords  *[]string `json:"descriptionKeywords,omitempty"`
	InputAttachmentTypes *[]string `json:"inputAttachmentTypes,omitempty"`
	Interceptors         *[]string `json:"interceptors,omitempty"`
	MaxInputAttachments  *int64    `json:"maxInputAttachments,omitempty"`
	Intro                *string   `json:"intro,omitempty"`
	Reference            *string   `json:"reference,omitempty"`
	OverrideName         *string   `json:"overrideName,omitempty"`
	BaseURL              *string   `json:"baseUrl,omitempty"`
	ResponsesEndpoint    *string   `json:"responsesEndpoint,omitempty"`
	// Defaults and CatalogProperties are free-form objects (MapStringObject in
	// the API), passed through as-is.
	Defaults          json.RawMessage `json:"defaults,omitempty"`
	CatalogProperties json.RawMessage `json:"catalogProperties,omitempty"`
	// ResponsesDefaults is a free-form object like Defaults, applied to Responses API requests.
	ResponsesDefaults json.RawMessage `json:"responsesDefaults,omitempty"`
}

func (c *Client) routerURL(bucket, path string) string {
	return c.baseURL + "/v1/routers/" + escapeSegment(bucket) + "/" + escapeSegment(path)
}

// GetRouter reads an API-managed router. A 404 returns (nil, nil).
func (c *Client) GetRouter(ctx context.Context, bucket, path string) (*Router, error) {
	return getResource[Router](ctx, c, c.routerURL(bucket, path))
}

// SaveRouter creates or replaces an router.
func (c *Client) SaveRouter(ctx context.Context, bucket, path string, router *Router) error {
	return saveResource(ctx, c, c.routerURL(bucket, path), router)
}

// DeleteRouter removes an router. A 404 is success.
func (c *Client) DeleteRouter(ctx context.Context, bucket, path string) error {
	return deleteResource(ctx, c, c.routerURL(bucket, path))
}

func (c *Client) fileRouterURL(name string) string {
	return c.baseURL + "/v1/admin/config/file/routers/" + escapeSegment(name)
}

// GetFileRouter reads a file-sourced router: one defined in DIAL
// Core's static configuration. The endpoint is read-only, so there is no Save
// or Delete. A 404 returns (nil, nil).
func (c *Client) GetFileRouter(ctx context.Context, name string) (*Router, error) {
	return getResource[Router](ctx, c, c.fileRouterURL(name))
}

// RouterDecision holds the decision-mode settings of a router. Its keys are
// camelCase; Core rejects the snake_case forms.
type RouterDecision struct {
	Body         *bool  `json:"body,omitempty"`
	MaxDecisions *int64 `json:"maxDecisions,omitempty"`
	TimeoutMs    *int64 `json:"timeoutMs,omitempty"`
}
