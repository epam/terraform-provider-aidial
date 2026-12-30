package provider

import (
	"context"
	"fmt"
	"strings"

	"github.com/epam/terraform-provider-aidial/internal/client"
	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

var (
	_ resource.Resource                = &pluginResource{}
	_ resource.ResourceWithImportState = &pluginResource{}
)

const pluginPreviewNote = "**Preview:** the DIAL Core plugin API is a preview (added in DIAL Core 0.51.0) and may change. " +
	"DIAL Core ships no plugin code of its own: `plugin_id` must name plugin code that your DIAL Core loads from a jar at start."

// pluginURLScheme is the scheme of the base URL that makes a deployment serve an
// interface through a plugin: `dial-plugin://<plugin name>`.
const pluginURLScheme = "dial-plugin://"

type pluginResource struct {
	client *client.Client
}

// pluginModel is the state of aidial_plugin and of the aidial_plugin data source.
type pluginModel struct {
	ID       types.String  `tfsdk:"id"`
	Bucket   types.String  `tfsdk:"bucket"`
	Path     types.String  `tfsdk:"path"`
	PluginID types.String  `tfsdk:"plugin_id"`
	Settings types.Dynamic `tfsdk:"settings"`
	URL      types.String  `tfsdk:"url"`
}

func (r *pluginResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_plugin"
}

func (r *pluginResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		MarkdownDescription: "Manages a plugin in DIAL Core (`PUT /v1/plugins/{bucket}/{path}`): a named instance of plugin code with its own settings. " +
			"A model, application or interceptor serves an interface through it when an `interfaces` entry has `base_url = aidial_plugin.example.url` (`dial-plugin://<path>`). " + pluginPreviewNote + " " +
			"DIAL Core checks `plugin_id` and `settings` against the plugin code on every write and answers 422 for an id no loaded code declares or settings the code rejects; the provider does not repeat those checks. " +
			"DIAL Core derives the plugin's name from the path, so `name` is not an attribute. DIAL Core lets you delete a plugin that a deployment still names; requests to that deployment then fail.",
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
				Description:   "Plugin name inside the bucket. DIAL Core accepts letters, digits and `._%:@[]()-`, so it cannot contain `/`.",
			},
			"plugin_id": schema.StringAttribute{
				Required:    true,
				Validators:  []validator.String{stringvalidator.LengthAtLeast(1)},
				Description: "Id of the plugin code that serves this instance, as its provider declares it (sent as `pluginId`). Which ids exist depends on the jars your DIAL Core loads at start.",
			},
			"settings": schema.DynamicAttribute{
				Optional: true,
				Description: "Settings of this instance (free-form object, sent as-is). Only the plugin code reads them and DIAL Core asks that code to check them. " +
					"DIAL Core stores them as written and returns them as written, so do not put secrets here.",
			},
			"url": schema.StringAttribute{
				Computed:      true,
				PlanModifiers: []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
				Description:   "The base URL that names this plugin: `dial-plugin://<path>`. Use it as the `base_url` of an `interfaces` entry so Terraform creates the plugin first.",
			},
		},
	}
}

func (r *pluginResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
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

// pluginToAPI converts a planned plugin into the body sent to DIAL Core. An
// unset `settings` is omitted; a configured `{}` is sent.
func pluginToAPI(model pluginModel) (*client.Plugin, error) {
	settings, err := freeFormObjectFromPlan("settings", model.Settings)
	if err != nil {
		return nil, err
	}
	return &client.Plugin{PluginID: model.PluginID.ValueString(), Settings: settings}, nil
}

// setPluginState maps an API plugin into state. `settings` keeps the prior value
// when Core returns equal JSON, and stays null when Core returns `{}` for a
// plugin configured without settings.
func setPluginState(state *pluginModel, p *client.Plugin) error {
	settings, err := freeFormObjectToState(state.Settings, p.Settings)
	if err != nil {
		return fmt.Errorf("settings: %w", err)
	}
	state.PluginID = types.StringValue(p.PluginID)
	state.Settings = settings
	state.ID = types.StringValue(state.Bucket.ValueString() + "/" + state.Path.ValueString())
	state.URL = types.StringValue(pluginURLScheme + state.Path.ValueString())
	return nil
}

// save PUTs the planned plugin and re-reads it, because PUT returns only the name.
func (r *pluginResource) save(ctx context.Context, plan *pluginModel, verb string) error {
	bucket, p := plan.Bucket.ValueString(), plan.Path.ValueString()
	body, err := pluginToAPI(*plan)
	if err != nil {
		return err
	}
	if err := r.client.SavePlugin(ctx, bucket, p, body); err != nil {
		return fmt.Errorf("failed to %s plugin: %w", verb, err)
	}
	saved, err := r.client.GetPlugin(ctx, bucket, p)
	if err != nil {
		return fmt.Errorf("failed to read %sd plugin: %w", verb, err)
	}
	if saved == nil {
		return fmt.Errorf("plugin not found after %s: the API returned success but the plugin could not be read", verb)
	}
	return setPluginState(plan, saved)
}

func (r *pluginResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var plan pluginModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}
	if err := r.save(ctx, &plan, "create"); err != nil {
		resp.Diagnostics.AddError("Failed to create plugin", err.Error())
		return
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

func (r *pluginResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state pluginModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	api, err := r.client.GetPlugin(ctx, state.Bucket.ValueString(), state.Path.ValueString())
	if err != nil {
		resp.Diagnostics.AddError("Failed to read plugin", err.Error())
		return
	}
	if api == nil {
		resp.State.RemoveResource(ctx)
		return
	}
	if err := setPluginState(&state, api); err != nil {
		resp.Diagnostics.AddError("Failed to read plugin", err.Error())
		return
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
}

func (r *pluginResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var plan pluginModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}
	if err := r.save(ctx, &plan, "update"); err != nil {
		resp.Diagnostics.AddError("Failed to update plugin", err.Error())
		return
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

func (r *pluginResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var state pluginModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	if err := r.client.DeletePlugin(ctx, state.Bucket.ValueString(), state.Path.ValueString()); err != nil {
		resp.Diagnostics.AddError("Failed to delete plugin", err.Error())
	}
}

func (r *pluginResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	parts := strings.SplitN(req.ID, "/", 2)
	if len(parts) != 2 || parts[0] == "" || parts[1] == "" {
		resp.Diagnostics.AddError("Invalid import ID", "Use terraform import aidial_plugin.example <bucket>/<path>.")
		return
	}
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("id"), req.ID)...)
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("bucket"), parts[0])...)
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("path"), parts[1])...)
}
