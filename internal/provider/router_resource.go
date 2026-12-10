package provider

import (
	"context"
	"fmt"
	"strings"

	"github.com/epam/terraform-provider-aidial/internal/client"
	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/boolplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/int64planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/setplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-framework/types/basetypes"
)

var (
	_ resource.Resource                = &routerResource{}
	_ resource.ResourceWithImportState = &routerResource{}

	_ resource.ResourceWithValidateConfig = &routerResource{}
)

type routerResource struct {
	client *client.Client
}

// routerModel is the state of aidial_router and of the
// aidial_router data source.
type routerModel struct {
	ID      types.String `tfsdk:"id"`
	Bucket  types.String `tfsdk:"bucket"`
	Path    types.String `tfsdk:"path"`
	Name    types.String `tfsdk:"name"`
	APIName types.String `tfsdk:"api_name"`

	routerBody
}

// routerBody holds every attribute of a router except its identity.
// It is kept separate so that all three entry points (resource, data source,
// file data source) share one mapping.
type routerBody struct {
	Description      types.String `tfsdk:"description"`
	DisplayName      types.String `tfsdk:"display_name"`
	DisplayVersion   types.String `tfsdk:"display_version"`
	IconURL          types.String `tfsdk:"icon_url"`
	CatalogSchemaID  types.String `tfsdk:"catalog_schema_id"`
	EditorURL        types.String `tfsdk:"editor_url"`
	ForwardAuthToken types.Bool   `tfsdk:"forward_auth_token"`
	AnalyticsSecured types.Bool   `tfsdk:"analytics_secured"`
	MaxRetryAttempts types.Int64  `tfsdk:"max_retry_attempts"`

	UserRoles      types.Set    `tfsdk:"user_roles"`
	DefaultHeaders types.Map    `tfsdk:"default_headers"`
	Features       types.Object `tfsdk:"features"`
	Interfaces     types.Map    `tfsdk:"interfaces"`

	ApplicationTypeSchemaID types.String  `tfsdk:"application_type_schema_id"`
	ApplicationProperties   types.Dynamic `tfsdk:"application_properties"`
	ResourceDependencies    types.List    `tfsdk:"resource_dependencies"`

	Mode     types.String `tfsdk:"mode"`
	Decision types.Object `tfsdk:"decision"`

	Defaults          types.Dynamic `tfsdk:"defaults"`
	CatalogProperties types.Dynamic `tfsdk:"catalog_properties"`
	ResponsesDefaults types.Dynamic `tfsdk:"responses_defaults"`

	Dependencies         types.Set `tfsdk:"dependencies"`
	DescriptionKeywords  types.Set `tfsdk:"description_keywords"`
	InputAttachmentTypes types.Set `tfsdk:"input_attachment_types"`
	Interceptors         types.Set `tfsdk:"interceptors"`

	MaxInputAttachments types.Int64  `tfsdk:"max_input_attachments"`
	Intro               types.String `tfsdk:"intro"`
	Reference           types.String `tfsdk:"reference"`
	OverrideName        types.String `tfsdk:"override_name"`
	BaseURL             types.String `tfsdk:"base_url"`
	ResponsesEndpoint   types.String `tfsdk:"responses_endpoint"`
}

func (r *routerResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_router"
}

func (r *routerResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	str := func(description string) schema.StringAttribute {
		return schema.StringAttribute{Optional: true, Description: description}
	}

	// DIAL Core reads these sets back as empty when they are not sent, so they
	// are computed too. UseStateForUnknown keeps them stable across updates.
	defaultedSet := func(description string) schema.SetAttribute {
		return schema.SetAttribute{Optional: true, Computed: true, ElementType: types.StringType, PlanModifiers: []planmodifier.Set{setplanmodifier.UseStateForUnknown()}, Description: description}
	}

	resp.Schema = schema.Schema{
		MarkdownDescription: "Manages a router in DIAL Core (`PUT /v1/routers/{bucket}/{path}`). A router declares `interfaces` (not an `endpoint`) and picks a deployment per request in `proxy` or `decision` mode. **Preview:** the DIAL Core router API is a preview (added in DIAL Core 0.51.0) and may change. Fields this resource does not model are not managed: a PUT replaces the whole document, so they are dropped on the next apply.",
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				Computed:      true,
				PlanModifiers: []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
				Description:   "Resource identifier in the form <bucket>/<path>.",
			},
			"bucket": schema.StringAttribute{
				Required:      true,
				Validators:    []validator.String{stringvalidator.OneOf(platformBucket)},
				PlanModifiers: []planmodifier.String{stringplanmodifier.RequiresReplace()},
				Description:   "Target DIAL bucket. Must be \"platform\".",
			},
			"path": schema.StringAttribute{
				Required:      true,
				Validators:    []validator.String{stringvalidator.LengthAtLeast(1)},
				PlanModifiers: []planmodifier.String{stringplanmodifier.RequiresReplace()},
				Description:   "Router path inside the bucket. DIAL Core accepts letters, digits and `._%:@[]()-`, so it cannot contain `/`.",
			},
			"name": schema.StringAttribute{
				Optional:      true,
				Computed:      true,
				PlanModifiers: []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
				Description:   "Router name sent in the DIAL API request body. DIAL Core derives the name from the bucket and path, so it can be omitted; then it is read back from the API.",
			},
			"api_name": schema.StringAttribute{
				Computed:      true,
				PlanModifiers: []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
				Description:   "Canonical router name returned by the DIAL API.",
			},
			"editor_url":                 str("URL of the router editor."),
			"application_type_schema_id": str("URI (`$id`) of the application type schema, for example the `schema_id` of an `aidial_application_type_schema`. DIAL Core accepts it only together with `application_properties` and only for a schema it knows."),
			"mode": schema.StringAttribute{
				Optional:    true,
				Validators:  []validator.String{stringvalidator.OneOf("proxy", "decision")},
				Description: "Router mode: `proxy` or `decision`. DIAL Core sets no default. It is not checked against `decision`.",
			},
			"decision": schema.SingleNestedAttribute{
				Optional:    true,
				Description: "Settings of the `decision` mode. The provider does not check them against `mode`; DIAL Core answers 422 when `decision` is set and `mode` is not `decision`.",
				Attributes: map[string]schema.Attribute{
					"body":          schema.BoolAttribute{Optional: true, Description: "Whether the decision request carries the request body."},
					"max_decisions": schema.Int64Attribute{Optional: true, Description: "Maximum number of decisions."},
					"timeout_ms":    schema.Int64Attribute{Optional: true, Description: "Decision timeout in milliseconds."},
				},
			},
			"application_properties": schema.DynamicAttribute{
				Optional:    true,
				Description: "Values for the properties of the application type schema (free-form object, sent to DIAL as-is). Required together with `application_type_schema_id`.",
			},
			"resource_dependencies": resourceDependenciesAttribute(),
			"description":           str("Router description."),
			"display_name":          str("Human-readable router name."),
			"display_version":       str("Version shown for the router."),
			"icon_url":              str("URL of the router icon."),
			"catalog_schema_id":     str("URI (`$id`) of the catalog schema describing `catalog_properties`, for example the `schema_id` of an `aidial_catalog_schema`."),
			// DIAL Core fills these two in when they are not sent, so they are
			// computed too. UseStateForUnknown keeps them stable across updates.
			"forward_auth_token": schema.BoolAttribute{
				Optional:      true,
				Computed:      true,
				PlanModifiers: []planmodifier.Bool{boolplanmodifier.UseStateForUnknown()},
				Description:   "Forward the caller's authorization token to the router. DIAL Core defaults to false.",
			},
			"analytics_secured": schema.BoolAttribute{
				Optional:      true,
				Computed:      true,
				PlanModifiers: []planmodifier.Bool{boolplanmodifier.UseStateForUnknown()},
				Description:   "Whether analytics records of calls to the router are secured. Needs DIAL Core 0.51.0 or newer (older versions answer 400). DIAL Core leaves it unset when you do not set it.",
			},
			"max_retry_attempts": schema.Int64Attribute{
				Optional:      true,
				Computed:      true,
				PlanModifiers: []planmodifier.Int64{int64planmodifier.UseStateForUnknown()},
				Description:   "Maximum number of retry attempts. DIAL Core defaults to 1.",
			},
			"user_roles": schema.SetAttribute{Optional: true, ElementType: types.StringType, Description: "Roles allowed to use the router."},
			"default_headers": schema.MapAttribute{
				Optional:    true,
				Computed:    true,
				ElementType: types.StringType,
				Description: "Additional headers sent with every request to the router's endpoint.",
			},
			"features":   featuresResourceAttribute(),
			"interfaces": interfacesResourceAttribute(),
			"defaults": schema.DynamicAttribute{
				Optional:    true,
				Description: "Default request parameters (free-form object, sent to DIAL as-is).",
			},
			"catalog_properties": schema.DynamicAttribute{
				Optional:    true,
				Description: "Catalog metadata of the router (free-form object, sent as `catalogProperties`).",
			},
			"responses_defaults": schema.DynamicAttribute{
				Optional:    true,
				Description: "Default request parameters for Responses API requests (free-form object, sent to DIAL as-is).",
			},
			"dependencies":           defaultedSet("Deployments the router depends on. DIAL Core defaults to none."),
			"description_keywords":   defaultedSet("Keywords describing the router. DIAL Core defaults to none."),
			"interceptors":           defaultedSet("Names of interceptors applied to the router's own requests. DIAL Core defaults to none."),
			"input_attachment_types": schema.SetAttribute{Optional: true, ElementType: types.StringType, Description: "MIME types of accepted input attachments."},
			"max_input_attachments":  schema.Int64Attribute{Optional: true, Description: "Maximum number of attachments in one request."},
			"intro":                  str("Introductory text shown for the router."),
			"reference":              str("Reference identifier of the router."),
			"override_name":          str("Override of the router name presented to clients."),
			"base_url":               str("Router-level base URL that completes `interfaces` entries without their own `base_url`."),
			"responses_endpoint":     str("Endpoint used for Responses API requests."),
		},
	}
}

// ValidateConfig checks what DIAL Core rejects: an application type schema
// without properties, or properties without a schema. Unknown values count as
// set.
func (r *routerResource) ValidateConfig(ctx context.Context, req resource.ValidateConfigRequest, resp *resource.ValidateConfigResponse) {
	var schemaID types.String
	var properties types.Dynamic
	resp.Diagnostics.Append(req.Config.GetAttribute(ctx, path.Root("application_type_schema_id"), &schemaID)...)
	resp.Diagnostics.Append(req.Config.GetAttribute(ctx, path.Root("application_properties"), &properties)...)
	if resp.Diagnostics.HasError() {
		return
	}
	if schemaID.IsNull() != properties.IsNull() {
		resp.Diagnostics.AddAttributeError(path.Root("application_type_schema_id"), "Incomplete application type schema",
			"`application_type_schema_id` and `application_properties` must be set together: DIAL Core rejects a router with only one of them.")
	}
}

func (r *routerResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
	if req.ProviderData == nil {
		return
	}
	c, ok := req.ProviderData.(*client.Client)
	if !ok {
		resp.Diagnostics.AddError("Invalid provider data", "Expected *client.Client")
		return
	}
	r.client = c
}

// routerFromPlan converts planned values to the API shape. Null and
// unknown attributes are not sent; a configured empty set is sent as [].
func routerFromPlan(ctx context.Context, plan routerModel) (*client.Router, error) {
	ic := &client.Router{
		Name:             plan.Name.ValueString(),
		Description:      stringPointer(plan.Description),
		DisplayName:      stringPointer(plan.DisplayName),
		DisplayVersion:   stringPointer(plan.DisplayVersion),
		IconURL:          stringPointer(plan.IconURL),
		CatalogSchemaID:  stringPointer(plan.CatalogSchemaID),
		EditorURL:        stringPointer(plan.EditorURL),
		Mode:             stringPointer(plan.Mode),
		ForwardAuthToken: boolPointer(plan.ForwardAuthToken),
		AnalyticsSecured: boolPointer(plan.AnalyticsSecured),
		MaxRetryAttempts: int64Pointer(plan.MaxRetryAttempts),

		MaxInputAttachments: int64Pointer(plan.MaxInputAttachments),
		Intro:               stringPointer(plan.Intro),
		Reference:           stringPointer(plan.Reference),
		OverrideName:        stringPointer(plan.OverrideName),
		BaseURL:             stringPointer(plan.BaseURL),
		ResponsesEndpoint:   stringPointer(plan.ResponsesEndpoint),
	}

	for _, list := range []struct {
		name   string
		value  types.Set
		target **[]string
	}{
		{"dependencies", plan.Dependencies, &ic.Dependencies},
		{"description_keywords", plan.DescriptionKeywords, &ic.DescriptionKeywords},
		{"input_attachment_types", plan.InputAttachmentTypes, &ic.InputAttachmentTypes},
		{"interceptors", plan.Interceptors, &ic.Interceptors},
	} {
		value, err := stringSetToAPI(ctx, list.value)
		if err != nil {
			return nil, fmt.Errorf("invalid %s: %w", list.name, err)
		}
		*list.target = value
	}

	userRoles, err := stringSetToAPI(ctx, plan.UserRoles)
	if err != nil {
		return nil, fmt.Errorf("invalid user_roles: %w", err)
	}
	ic.UserRoles = userRoles

	headers, err := optionalStringMap(ctx, plan.DefaultHeaders, "default_headers")
	if err != nil {
		return nil, err
	}
	ic.DefaultHeaders = headers

	ic.Features = featuresFromObject(ctx, plan.Features)

	interfaces, err := interfacesFromMap(ctx, plan.Interfaces)
	if err != nil {
		return nil, err
	}
	ic.Interfaces = interfaces

	if ic.Defaults, err = freeFormObjectFromPlan("defaults", plan.Defaults); err != nil {
		return nil, err
	}
	if ic.CatalogProperties, err = freeFormObjectFromPlan("catalog_properties", plan.CatalogProperties); err != nil {
		return nil, err
	}
	ic.ApplicationTypeSchemaID = stringPointer(plan.ApplicationTypeSchemaID)
	if ic.ApplicationProperties, err = freeFormObjectFromPlan("application_properties", plan.ApplicationProperties); err != nil {
		return nil, err
	}
	if ic.ResourceDependencies, err = resourceDependenciesFromList(ctx, plan.ResourceDependencies); err != nil {
		return nil, err
	}
	if ic.Decision, err = routerDecisionFromObject(ctx, plan.Decision); err != nil {
		return nil, err
	}
	if ic.ResponsesDefaults, err = freeFormObjectFromPlan("responses_defaults", plan.ResponsesDefaults); err != nil {
		return nil, err
	}
	return ic, nil
}

// setRouterState maps an API router into state. Existing values in
// state act as the prior value for free-form attributes.
func setRouterState(ctx context.Context, state *routerModel, ic *client.Router) error {
	state.APIName = types.StringValue(ic.Name)
	if state.Name.IsNull() || state.Name.IsUnknown() {
		state.Name = types.StringValue(ic.Name)
	}
	return setRouterBodyState(ctx, &state.routerBody, ic)
}

func setRouterBodyState(ctx context.Context, state *routerBody, ic *client.Router) error {
	state.Description = stringValue(ic.Description)
	state.DisplayName = stringValue(ic.DisplayName)
	state.DisplayVersion = stringValue(ic.DisplayVersion)
	state.IconURL = stringValue(ic.IconURL)
	state.CatalogSchemaID = stringValue(ic.CatalogSchemaID)
	state.EditorURL = stringValue(ic.EditorURL)
	state.Mode = stringValue(ic.Mode)
	state.ApplicationTypeSchemaID = stringValue(ic.ApplicationTypeSchemaID)
	state.ForwardAuthToken = boolValue(ic.ForwardAuthToken)
	state.AnalyticsSecured = boolValue(ic.AnalyticsSecured)
	state.MaxRetryAttempts = int64Value(ic.MaxRetryAttempts)

	userRoles, err := stringSetFromAPI(ctx, ic.UserRoles)
	if err != nil {
		return fmt.Errorf("failed to set user_roles: %w", err)
	}
	state.UserRoles = userRoles

	headers := ic.DefaultHeaders
	if headers == nil {
		headers = map[string]string{}
	}
	headersValue, diags := types.MapValueFrom(ctx, types.StringType, headers)
	if diags.HasError() {
		return fmt.Errorf("failed to set default_headers: %s", diags.Errors()[0].Summary())
	}
	state.DefaultHeaders = headersValue

	features, err := featuresToObject(ctx, state.Features, ic.Features)
	if err != nil {
		return err
	}
	state.Features = features

	interfaces, err := interfacesToMap(ctx, state.Interfaces, ic.Interfaces)
	if err != nil {
		return err
	}
	state.Interfaces = interfaces

	if state.Defaults, err = freeFormObjectToState(state.Defaults, ic.Defaults); err != nil {
		return fmt.Errorf("failed to set defaults: %w", err)
	}
	if state.CatalogProperties, err = freeFormObjectToState(state.CatalogProperties, ic.CatalogProperties); err != nil {
		return fmt.Errorf("failed to set catalog_properties: %w", err)
	}
	if state.ApplicationProperties, err = freeFormObjectToState(state.ApplicationProperties, ic.ApplicationProperties); err != nil {
		return fmt.Errorf("failed to set application_properties: %w", err)
	}
	if state.ResourceDependencies, err = resourceDependenciesToList(ctx, state.ResourceDependencies, ic.ResourceDependencies); err != nil {
		return err
	}
	if state.Decision, err = routerDecisionToObject(ic.Decision); err != nil {
		return err
	}
	if state.ResponsesDefaults, err = freeFormObjectToState(state.ResponsesDefaults, ic.ResponsesDefaults); err != nil {
		return fmt.Errorf("failed to set responses_defaults: %w", err)
	}

	state.MaxInputAttachments = int64Value(ic.MaxInputAttachments)
	state.Intro = stringValue(ic.Intro)
	state.Reference = stringValue(ic.Reference)
	state.OverrideName = stringValue(ic.OverrideName)
	state.BaseURL = stringValue(ic.BaseURL)
	state.ResponsesEndpoint = stringValue(ic.ResponsesEndpoint)

	for _, list := range []struct {
		name   string
		value  *[]string
		target *types.Set
	}{
		{"dependencies", ic.Dependencies, &state.Dependencies},
		{"description_keywords", ic.DescriptionKeywords, &state.DescriptionKeywords},
		{"input_attachment_types", ic.InputAttachmentTypes, &state.InputAttachmentTypes},
		{"interceptors", ic.Interceptors, &state.Interceptors},
	} {
		value, err := stringSetFromAPI(ctx, list.value)
		if err != nil {
			return fmt.Errorf("failed to set %s: %w", list.name, err)
		}
		*list.target = value
	}
	return nil
}

func routerID(bucket, path types.String) types.String {
	return types.StringValue(bucket.ValueString() + "/" + path.ValueString())
}

// save PUTs the planned router and re-reads it, because PUT returns only
// the name.
func (r *routerResource) save(ctx context.Context, plan *routerModel, verb string) error {
	ic, err := routerFromPlan(ctx, *plan)
	if err != nil {
		return fmt.Errorf("invalid router configuration: %w", err)
	}
	bucket, path := plan.Bucket.ValueString(), plan.Path.ValueString()
	if err := r.client.SaveRouter(ctx, bucket, path, ic); err != nil {
		return fmt.Errorf("failed to %s router: %w", verb, err)
	}
	saved, err := r.client.GetRouter(ctx, bucket, path)
	if err != nil {
		return fmt.Errorf("failed to read %sd router: %w", verb, err)
	}
	if saved == nil {
		return fmt.Errorf("router not found after %s: the API returned success but the router could not be read", verb)
	}
	plan.ID = routerID(plan.Bucket, plan.Path)
	if err := setRouterState(ctx, plan, saved); err != nil {
		return fmt.Errorf("failed to store router state: %w", err)
	}
	return nil
}

func (r *routerResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var plan routerModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}
	if err := r.save(ctx, &plan, "create"); err != nil {
		resp.Diagnostics.AddError("Failed to create router", err.Error())
		return
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

func (r *routerResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state routerModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	ic, err := r.client.GetRouter(ctx, state.Bucket.ValueString(), state.Path.ValueString())
	if err != nil {
		resp.Diagnostics.AddError("Failed to read router", err.Error())
		return
	}
	if ic == nil {
		resp.State.RemoveResource(ctx)
		return
	}

	if err := setRouterState(ctx, &state, ic); err != nil {
		resp.Diagnostics.AddError("Failed to store router state", err.Error())
		return
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
}

func (r *routerResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var plan routerModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}
	if err := r.save(ctx, &plan, "update"); err != nil {
		resp.Diagnostics.AddError("Failed to update router", err.Error())
		return
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

func (r *routerResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var state routerModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	if err := r.client.DeleteRouter(ctx, state.Bucket.ValueString(), state.Path.ValueString()); err != nil {
		resp.Diagnostics.AddError("Failed to delete router", err.Error())
	}
}

func (r *routerResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	parts := strings.SplitN(req.ID, "/", 2)
	if len(parts) != 2 || parts[0] == "" || parts[1] == "" {
		resp.Diagnostics.AddError(
			"Invalid import ID",
			"Use terraform import aidial_router.example <bucket>/<path>.",
		)
		return
	}

	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("id"), req.ID)...)
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("bucket"), parts[0])...)
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("path"), parts[1])...)
}

var routerDecisionAttrTypes = map[string]attr.Type{
	"body":          types.BoolType,
	"max_decisions": types.Int64Type,
	"timeout_ms":    types.Int64Type,
}

type routerDecisionModel struct {
	Body         types.Bool  `tfsdk:"body"`
	MaxDecisions types.Int64 `tfsdk:"max_decisions"`
	TimeoutMs    types.Int64 `tfsdk:"timeout_ms"`
}

func routerDecisionFromObject(ctx context.Context, value types.Object) (*client.RouterDecision, error) {
	if value.IsNull() || value.IsUnknown() {
		return nil, nil
	}
	var model routerDecisionModel
	if diags := value.As(ctx, &model, basetypes.ObjectAsOptions{}); diags.HasError() {
		return nil, fmt.Errorf("invalid decision: %s", diags.Errors()[0].Summary())
	}
	return &client.RouterDecision{
		Body:         boolPointer(model.Body),
		MaxDecisions: int64Pointer(model.MaxDecisions),
		TimeoutMs:    int64Pointer(model.TimeoutMs),
	}, nil
}

// routerDecisionToObject maps the API decision to state. Core omits the key
// when it is not set, which reads back as null.
func routerDecisionToObject(decision *client.RouterDecision) (types.Object, error) {
	if decision == nil {
		return types.ObjectNull(routerDecisionAttrTypes), nil
	}
	obj, diags := types.ObjectValue(routerDecisionAttrTypes, map[string]attr.Value{
		"body":          boolValue(decision.Body),
		"max_decisions": int64Value(decision.MaxDecisions),
		"timeout_ms":    int64Value(decision.TimeoutMs),
	})
	if diags.HasError() {
		return types.ObjectNull(routerDecisionAttrTypes), fmt.Errorf("failed to set decision: %s", diags.Errors()[0].Summary())
	}
	return obj, nil
}
