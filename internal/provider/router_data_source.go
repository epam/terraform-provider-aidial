package provider

import (
	"context"
	"fmt"

	"github.com/epam/terraform-provider-aidial/internal/client"
	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

var (
	_ datasource.DataSource = &routerDataSource{}
	_ datasource.DataSource = &fileRouterDataSource{}
)

// routerDataSourceBodyAttributes are the computed attributes shared by the
// aidial_router and aidial_file_router data sources. They mirror the
// aidial_router resource.
func routerDataSourceBodyAttributes() map[string]schema.Attribute {
	str := func(description string) schema.StringAttribute {
		return schema.StringAttribute{Computed: true, Description: description}
	}
	attributes := map[string]schema.Attribute{
		"editor_url":                 str("URL of the router editor."),
		"application_type_schema_id": str("URI (`$id`) of the application type schema."),
		"application_properties":     schema.DynamicAttribute{Computed: true, Description: "Values for the properties of the application type schema (free-form object)."},
		"mode":                       str("Router mode: `proxy` or `decision`."),
		"decision": schema.SingleNestedAttribute{
			Computed:    true,
			Description: "Settings of the `decision` mode.",
			Attributes: map[string]schema.Attribute{
				"body":          schema.BoolAttribute{Computed: true, Description: "Whether the decision request carries the request body."},
				"max_decisions": schema.Int64Attribute{Computed: true, Description: "Maximum number of decisions."},
				"timeout_ms":    schema.Int64Attribute{Computed: true, Description: "Decision timeout in milliseconds."},
			},
		},
		"description":        str("Router description."),
		"display_name":       str("Human-readable router name."),
		"display_version":    str("Version shown for the router."),
		"icon_url":           str("URL of the router icon."),
		"catalog_schema_id":  str("URI (`$id`) of the catalog schema describing `catalog_properties`."),
		"forward_auth_token": schema.BoolAttribute{Computed: true, Description: "Whether the caller's authorization token is forwarded to the router."},
		"analytics_secured":  schema.BoolAttribute{Computed: true, Description: "Whether analytics records of calls to the router are secured."},
		"max_retry_attempts": schema.Int64Attribute{Computed: true, Description: "Maximum number of retry attempts."},
		"user_roles":         schema.SetAttribute{Computed: true, ElementType: types.StringType, Description: "Roles allowed to use the router."},
		"default_headers": schema.MapAttribute{
			Computed:    true,
			ElementType: types.StringType,
			Description: "Additional headers sent with every request to the router's endpoint.",
		},
		"features":           featuresDataSourceAttribute(),
		"interfaces":         interfacesDataSourceAttribute(),
		"defaults":           schema.DynamicAttribute{Computed: true, Description: "Default request parameters (free-form object)."},
		"catalog_properties": schema.DynamicAttribute{Computed: true, Description: "Catalog metadata of the router (free-form object)."},

		"responses_defaults":     schema.DynamicAttribute{Computed: true, Description: "Default request parameters for Responses API requests (free-form object)."},
		"dependencies":           schema.SetAttribute{Computed: true, ElementType: types.StringType, Description: "Deployments the router depends on."},
		"description_keywords":   schema.SetAttribute{Computed: true, ElementType: types.StringType, Description: "Keywords describing the router."},
		"interceptors":           schema.SetAttribute{Computed: true, ElementType: types.StringType, Description: "Names of interceptors applied to the router's own requests."},
		"input_attachment_types": schema.SetAttribute{Computed: true, ElementType: types.StringType, Description: "MIME types of accepted input attachments."},
		"max_input_attachments":  schema.Int64Attribute{Computed: true, Description: "Maximum number of attachments in one request."},
		"intro":                  str("Introductory text shown for the router."),
		"reference":              str("Reference identifier of the router."),
		"override_name":          str("Override of the router name presented to clients."),
		"base_url":               str("Router-level base URL that completes `interfaces` entries without their own `base_url`."),
		"responses_endpoint":     str("Endpoint used for Responses API requests."),
	}
	attributes["resource_dependencies"] = applicationNestedDataSourceAttributes()["resource_dependencies"]
	return attributes
}

// routerDataSource reads an API-managed router stored in DIAL Core
// resource storage at <bucket>/<path>. Routers from static configuration
// are read by aidial_file_router.
type routerDataSource struct{ client *client.Client }

func (d *routerDataSource) Metadata(_ context.Context, req datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_router"
}

func (d *routerDataSource) Schema(_ context.Context, _ datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	attributes := routerDataSourceBodyAttributes()
	attributes["id"] = schema.StringAttribute{Computed: true, Description: "Resource identifier in the form <bucket>/<path>."}
	attributes["bucket"] = schema.StringAttribute{
		Required:    true,
		Validators:  []validator.String{stringvalidator.OneOf(platformBucket)},
		Description: "DIAL bucket. Must be \"platform\".",
	}
	attributes["path"] = schema.StringAttribute{
		Required:    true,
		Validators:  []validator.String{stringvalidator.LengthAtLeast(1)},
		Description: "Router path inside the bucket.",
	}
	attributes["name"] = schema.StringAttribute{Computed: true, Description: "Router name returned by the DIAL API."}
	attributes["api_name"] = schema.StringAttribute{Computed: true, Description: "Canonical router name returned by the DIAL API."}

	resp.Schema = schema.Schema{
		MarkdownDescription: "Reads an existing router stored in DIAL Core resource storage without managing it. **Preview:** the DIAL Core router API is a preview and may change. Use `aidial_file_router` for routers defined in static (file) configuration.",
		Attributes:          attributes,
	}
}

func (d *routerDataSource) Configure(_ context.Context, req datasource.ConfigureRequest, resp *datasource.ConfigureResponse) {
	if req.ProviderData == nil {
		return
	}
	c, ok := req.ProviderData.(*client.Client)
	if !ok {
		resp.Diagnostics.AddError("Invalid provider data", "Expected *client.Client")
		return
	}
	d.client = c
}

func (d *routerDataSource) Read(ctx context.Context, req datasource.ReadRequest, resp *datasource.ReadResponse) {
	var config routerModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &config)...)
	if resp.Diagnostics.HasError() {
		return
	}

	bucket, path := config.Bucket.ValueString(), config.Path.ValueString()
	ic, err := d.client.GetRouter(ctx, bucket, path)
	if err != nil {
		resp.Diagnostics.AddError("Failed to read router", err.Error())
		return
	}
	if ic == nil {
		resp.Diagnostics.AddError(
			"Router not found",
			fmt.Sprintf("No router exists at bucket %q, path %q. This data source only reads routers in resource storage; use aidial_file_router for static-configuration routers.", bucket, path),
		)
		return
	}

	// A data source has no prior state: start from a clean model so that no
	// configuration value leaks into free-form attributes.
	state := routerModel{Bucket: config.Bucket, Path: config.Path, ID: routerID(config.Bucket, config.Path), Name: types.StringNull()}
	if err := setRouterState(ctx, &state, ic); err != nil {
		resp.Diagnostics.AddError("Failed to store router state", err.Error())
		return
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
}

// fileRouterModel is the state of the aidial_file_router data source.
type fileRouterModel struct {
	Name types.String `tfsdk:"name"`

	routerBody
}

// fileRouterDataSource reads a router defined in DIAL Core's static
// configuration, which has no bucket or path.
type fileRouterDataSource struct{ client *client.Client }

func (d *fileRouterDataSource) Metadata(_ context.Context, req datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_file_router"
}

func (d *fileRouterDataSource) Schema(_ context.Context, _ datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	attributes := routerDataSourceBodyAttributes()
	attributes["name"] = schema.StringAttribute{
		Required:    true,
		Validators:  []validator.String{stringvalidator.LengthAtLeast(1)},
		Description: "Name of the router in DIAL Core's static configuration.",
	}

	resp.Schema = schema.Schema{
		MarkdownDescription: "Reads a router defined in DIAL Core's static (file) configuration. **Preview:** the DIAL Core router API is a preview and may change. Routers stored in resource storage are read by `aidial_router`.",
		Attributes:          attributes,
	}
}

func (d *fileRouterDataSource) Configure(_ context.Context, req datasource.ConfigureRequest, resp *datasource.ConfigureResponse) {
	if req.ProviderData == nil {
		return
	}
	c, ok := req.ProviderData.(*client.Client)
	if !ok {
		resp.Diagnostics.AddError("Invalid provider data", "Expected *client.Client")
		return
	}
	d.client = c
}

func (d *fileRouterDataSource) Read(ctx context.Context, req datasource.ReadRequest, resp *datasource.ReadResponse) {
	var config fileRouterModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &config)...)
	if resp.Diagnostics.HasError() {
		return
	}

	name := config.Name.ValueString()
	ic, err := d.client.GetFileRouter(ctx, name)
	if err != nil {
		resp.Diagnostics.AddError("Failed to read file-sourced router", err.Error())
		return
	}
	if ic == nil {
		resp.Diagnostics.AddError(
			"File-sourced router not found",
			fmt.Sprintf("No file-sourced router named %q was found. This data source only sees routers defined in DIAL Core's static configuration, not resource-storage routers managed by aidial_router.", name),
		)
		return
	}

	state := fileRouterModel{Name: config.Name}
	if err := setRouterBodyState(ctx, &state.routerBody, ic); err != nil {
		resp.Diagnostics.AddError("Failed to store router state", err.Error())
		return
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
}
