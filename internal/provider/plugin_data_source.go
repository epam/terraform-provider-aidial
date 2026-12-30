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
	_ datasource.DataSource = &pluginDataSource{}
	_ datasource.DataSource = &filePluginDataSource{}
)

// pluginDataSourceBodyAttributes are the computed attributes shared by the
// aidial_plugin and aidial_file_plugin data sources. They mirror the
// aidial_plugin resource.
func pluginDataSourceBodyAttributes() map[string]schema.Attribute {
	return map[string]schema.Attribute{
		"plugin_id": schema.StringAttribute{Computed: true, Description: "Id of the plugin code that serves this instance."},
		"settings": schema.DynamicAttribute{
			Computed:    true,
			Description: "Settings of this instance (free-form object). Null when the plugin has none.",
		},
		"url": schema.StringAttribute{Computed: true, Description: "The base URL that names this plugin: `dial-plugin://<name>`."},
	}
}

// pluginDataSource reads an API-managed plugin stored in DIAL Core resource
// storage at <bucket>/<path>. Plugins from static configuration are read by
// aidial_file_plugin.
type pluginDataSource struct{ client *client.Client }

func (d *pluginDataSource) Metadata(_ context.Context, req datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_plugin"
}

func (d *pluginDataSource) Schema(_ context.Context, _ datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	attributes := pluginDataSourceBodyAttributes()
	attributes["id"] = schema.StringAttribute{Computed: true, Description: "Identifier in the form <bucket>/<path>."}
	attributes["bucket"] = schema.StringAttribute{
		Required:    true,
		Validators:  []validator.String{stringvalidator.OneOf(platformBucket)},
		Description: "DIAL bucket. Must be \"platform\".",
	}
	attributes["path"] = schema.StringAttribute{
		Required:    true,
		Validators:  []validator.String{stringvalidator.LengthAtLeast(1)},
		Description: "Plugin name inside the bucket.",
	}

	resp.Schema = schema.Schema{
		MarkdownDescription: "Looks up a DIAL Core plugin (`GET /v1/plugins/{bucket}/{path}`) without managing it. " + pluginPreviewNote,
		Attributes:          attributes,
	}
}

func (d *pluginDataSource) Configure(_ context.Context, req datasource.ConfigureRequest, resp *datasource.ConfigureResponse) {
	if c := configureDataSourceClient(req, resp); c != nil {
		d.client = c
	}
}

func (d *pluginDataSource) Read(ctx context.Context, req datasource.ReadRequest, resp *datasource.ReadResponse) {
	var state pluginModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	bucket, p := state.Bucket.ValueString(), state.Path.ValueString()
	api, err := d.client.GetPlugin(ctx, bucket, p)
	if err != nil {
		resp.Diagnostics.AddError("Failed to read plugin", err.Error())
		return
	}
	if api == nil {
		resp.Diagnostics.AddError("Plugin not found", fmt.Sprintf("No plugin exists at bucket %q, path %q.", bucket, p))
		return
	}
	if err := setPluginState(&state, api); err != nil {
		resp.Diagnostics.AddError("Failed to read plugin", err.Error())
		return
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
}

// filePluginModel is the state of the aidial_file_plugin data source.
type filePluginModel struct {
	Name     types.String  `tfsdk:"name"`
	PluginID types.String  `tfsdk:"plugin_id"`
	Settings types.Dynamic `tfsdk:"settings"`
	URL      types.String  `tfsdk:"url"`
}

// filePluginDataSource reads a plugin defined in DIAL Core's static
// configuration, which has no bucket or path.
type filePluginDataSource struct{ client *client.Client }

func (d *filePluginDataSource) Metadata(_ context.Context, req datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_file_plugin"
}

func (d *filePluginDataSource) Schema(_ context.Context, _ datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	attributes := pluginDataSourceBodyAttributes()
	attributes["name"] = schema.StringAttribute{
		Required:    true,
		Validators:  []validator.String{stringvalidator.LengthAtLeast(1)},
		Description: "Name of the plugin in DIAL Core's static configuration.",
	}

	resp.Schema = schema.Schema{
		MarkdownDescription: "Reads a plugin defined in DIAL Core's static (file) configuration. Plugins stored in resource storage are read by `aidial_plugin`. " + pluginPreviewNote,
		Attributes:          attributes,
	}
}

func (d *filePluginDataSource) Configure(_ context.Context, req datasource.ConfigureRequest, resp *datasource.ConfigureResponse) {
	if c := configureDataSourceClient(req, resp); c != nil {
		d.client = c
	}
}

func (d *filePluginDataSource) Read(ctx context.Context, req datasource.ReadRequest, resp *datasource.ReadResponse) {
	var config filePluginModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &config)...)
	if resp.Diagnostics.HasError() {
		return
	}

	name := config.Name.ValueString()
	api, err := d.client.GetFilePlugin(ctx, name)
	if err != nil {
		resp.Diagnostics.AddError("Failed to read file-sourced plugin", err.Error())
		return
	}
	if api == nil {
		resp.Diagnostics.AddError(
			"File-sourced plugin not found",
			fmt.Sprintf("No file-sourced plugin named %q was found. This data source only sees plugins defined in DIAL Core's static configuration, not resource-storage plugins managed by aidial_plugin.", name),
		)
		return
	}

	settings, err := freeFormObjectToState(types.DynamicNull(), api.Settings)
	if err != nil {
		resp.Diagnostics.AddError("Failed to read file-sourced plugin", fmt.Sprintf("settings: %s", err))
		return
	}
	state := filePluginModel{
		Name:     config.Name,
		PluginID: types.StringValue(api.PluginID),
		Settings: settings,
		URL:      types.StringValue(pluginURLScheme + name),
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
}
