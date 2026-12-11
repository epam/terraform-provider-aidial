package provider

import (
	"context"

	"github.com/epam/terraform-provider-aidial/internal/client"
	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

var (
	_ datasource.DataSource = &globalSettingsDataSource{}
	_ datasource.DataSource = &fileGlobalSettingsDataSource{}
)

// globalSettingsDataSourceBodyAttributes are the computed attributes shared by
// the aidial_global_settings and aidial_file_global_settings data sources. They
// mirror the aidial_global_settings resource.
func globalSettingsDataSourceBodyAttributes() map[string]schema.Attribute {
	str := func(description string) schema.StringAttribute {
		return schema.StringAttribute{Computed: true, Description: description}
	}
	return map[string]schema.Attribute{
		"global_interceptors":   schema.ListAttribute{Computed: true, ElementType: types.StringType, Description: "Names of interceptors applied to every request, in order."},
		"retriable_error_codes": schema.SetAttribute{Computed: true, ElementType: types.Int64Type, Description: "HTTP status codes of upstream responses that DIAL Core retries."},
		"rate_limit_schedule": schema.SingleNestedAttribute{
			Computed:    true,
			Description: "When and in which timezone DIAL Core resets rate limits.",
			Attributes: map[string]schema.Attribute{
				"reset_time":     str("Time of day of the reset."),
				"timezone":       str("Timezone of the reset."),
				"week_start_day": str("First day of the week."),
			},
		},
		"spending_limits": schema.SingleNestedAttribute{
			Computed:    true,
			Description: "Spending-limit enforcement.",
			Attributes: map[string]schema.Attribute{
				"default_cost_object":   str("Cost object used when a request names none."),
				"mode":                  str("Enforcement mode: `off`, `shadow` or `enforce`."),
				"auto_budget_selection": schema.BoolAttribute{Computed: true, Description: "Whether DIAL Core selects a budget automatically."},
				"budget_mandatory":      schema.BoolAttribute{Computed: true, Description: "Whether a request must name a budget."},
			},
		},
		"analytics": schema.SingleNestedAttribute{
			Computed:    true,
			Description: "Analytics settings.",
			Attributes: map[string]schema.Attribute{
				"secured_subject": schema.ListNestedAttribute{
					Computed:    true,
					Description: "Rules selecting the subjects whose analytics records are secured.",
					NestedObject: schema.NestedAttributeObject{
						Attributes: map[string]schema.Attribute{
							"function": str("Rule function."),
							"source":   str("Claim or attribute the rule reads."),
							"targets":  schema.ListAttribute{Computed: true, ElementType: types.StringType, Description: "Values the source is compared with."},
						},
					},
				},
			},
		},
	}
}

// globalSettingsDataSource reads the API-managed global settings.
type globalSettingsDataSource struct{ client *client.Client }

type globalSettingsDataSourceModel struct {
	ID     types.String `tfsdk:"id"`
	Bucket types.String `tfsdk:"bucket"`

	globalSettingsBody
}

func (d *globalSettingsDataSource) Metadata(_ context.Context, req datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_global_settings"
}

func (d *globalSettingsDataSource) Schema(_ context.Context, _ datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	attributes := globalSettingsDataSourceBodyAttributes()
	attributes["id"] = schema.StringAttribute{Computed: true, Description: "Identifier in the form <bucket>/global."}
	attributes["bucket"] = schema.StringAttribute{Required: true, Validators: []validator.String{stringvalidator.OneOf(platformBucket)}, Description: "DIAL bucket. Must be \"platform\"."}
	resp.Schema = schema.Schema{
		MarkdownDescription: "Looks up the API-managed DIAL Core global settings without managing them. Settings from static configuration are read by `aidial_file_global_settings`.",
		Attributes:          attributes,
	}
}

func (d *globalSettingsDataSource) Configure(_ context.Context, req datasource.ConfigureRequest, resp *datasource.ConfigureResponse) {
	if c := configureDataSourceClient(req, resp); c != nil {
		d.client = c
	}
}

func (d *globalSettingsDataSource) Read(ctx context.Context, req datasource.ReadRequest, resp *datasource.ReadResponse) {
	var state globalSettingsDataSourceModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	bucket := state.Bucket.ValueString()
	api, err := d.client.GetGlobalSettings(ctx, bucket)
	if err != nil {
		resp.Diagnostics.AddError("Failed to read global settings", err.Error())
		return
	}
	if api == nil {
		resp.Diagnostics.AddError("Global settings not found", "The global settings do not exist in this bucket.")
		return
	}

	mapped, diags := globalSettingsFromAPI(ctx, globalSettingsBody{}, api)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}
	state.globalSettingsBody = mapped
	state.ID = types.StringValue(bucket + "/" + globalSettingsPathSegment)
	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
}

// fileGlobalSettingsDataSource reads the global settings defined in DIAL
// Core's static configuration. They are a singleton, so it takes no arguments.
type fileGlobalSettingsDataSource struct{ client *client.Client }

type fileGlobalSettingsDataSourceModel struct {
	ID types.String `tfsdk:"id"`

	globalSettingsBody
}

func (d *fileGlobalSettingsDataSource) Metadata(_ context.Context, req datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_file_global_settings"
}

func (d *fileGlobalSettingsDataSource) Schema(_ context.Context, _ datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	attributes := globalSettingsDataSourceBodyAttributes()
	attributes["id"] = schema.StringAttribute{Computed: true, Description: "Always `global`."}
	resp.Schema = schema.Schema{
		MarkdownDescription: "Reads the global settings defined in DIAL Core's static configuration (`/v1/admin/config/file/settings/global`). The endpoint is read-only and needs administrator access. The settings are a singleton, so there are no arguments. Settings stored through the API are read by `aidial_global_settings`.",
		Attributes:          attributes,
	}
}

func (d *fileGlobalSettingsDataSource) Configure(_ context.Context, req datasource.ConfigureRequest, resp *datasource.ConfigureResponse) {
	if c := configureDataSourceClient(req, resp); c != nil {
		d.client = c
	}
}

func (d *fileGlobalSettingsDataSource) Read(ctx context.Context, _ datasource.ReadRequest, resp *datasource.ReadResponse) {
	api, err := d.client.GetFileGlobalSettings(ctx)
	if err != nil {
		resp.Diagnostics.AddError("Failed to read file global settings", err.Error())
		return
	}
	if api == nil {
		resp.Diagnostics.AddError("Global settings not found", "DIAL Core's static configuration defines no global settings.")
		return
	}

	mapped, diags := globalSettingsFromAPI(ctx, globalSettingsBody{}, api)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}
	state := fileGlobalSettingsDataSourceModel{ID: types.StringValue(globalSettingsPathSegment), globalSettingsBody: mapped}
	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
}
