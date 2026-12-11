package provider

import (
	"context"
	"fmt"
	"strings"

	"github.com/epam/terraform-provider-aidial/internal/client"
	"github.com/hashicorp/terraform-plugin-framework-validators/listvalidator"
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
	_ resource.Resource                = &packageResource{}
	_ resource.ResourceWithImportState = &packageResource{}
)

const packagePreviewNote = "**Preview:** the DIAL Core package API is a preview (added in DIAL Core 0.51.0) and may change."

type packageResource struct {
	client *client.Client
}

// packageModel is the state of aidial_package and of the aidial_package data source.
type packageModel struct {
	ID          types.String `tfsdk:"id"`
	Bucket      types.String `tfsdk:"bucket"`
	Path        types.String `tfsdk:"path"`
	Deployments types.List   `tfsdk:"deployments"`
	Description types.String `tfsdk:"description"`
	Reference   types.String `tfsdk:"reference"`
}

func (r *packageResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_package"
}

func (r *packageResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		MarkdownDescription: "Manages a package in DIAL Core (`PUT /v1/packages/{bucket}/{path}`): a named group of deployments that a policy can reference as `@<package>` in its `object`. " + packagePreviewNote + " " +
			"DIAL Core derives the package's name from the path, so `name` is not an attribute. A package cannot be deleted while a policy references it; use `reference` in `aidial_policy.object` so Terraform orders the two.",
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
				Description:   "Package name inside the bucket. DIAL Core accepts letters, digits and `._%:@[]()-`, so it cannot contain `/`.",
			},
			"deployments": schema.ListAttribute{
				Required:    true,
				ElementType: types.StringType,
				Validators:  []validator.List{listvalidator.SizeAtLeast(1)},
				Description: "Names of the deployments in the package. DIAL Core keeps the order and rejects an empty list.",
			},
			"description": schema.StringAttribute{Optional: true, Description: "Free-form description."},
			"reference": schema.StringAttribute{
				Computed:      true,
				PlanModifiers: []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
				Description:   "How a policy refers to the package: `@<path>`. Use it in `aidial_policy.object`.",
			},
		},
	}
}

func (r *packageResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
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

func packageToAPI(ctx context.Context, model packageModel) (*client.Package, error) {
	deployments := []string{}
	if !model.Deployments.IsNull() && !model.Deployments.IsUnknown() {
		if diags := model.Deployments.ElementsAs(ctx, &deployments, false); diags.HasError() {
			return nil, fmt.Errorf("deployments: %v", diags)
		}
	}
	return &client.Package{Deployments: deployments, Description: stringPointer(model.Description)}, nil
}

// setPackageState maps an API package into state as Core returned it.
func setPackageState(ctx context.Context, state *packageModel, p *client.Package) error {
	deployments, diags := types.ListValueFrom(ctx, types.StringType, p.Deployments)
	if diags.HasError() {
		return fmt.Errorf("deployments: %v", diags)
	}
	state.Deployments = deployments
	state.Description = stringValue(p.Description)
	state.ID = types.StringValue(state.Bucket.ValueString() + "/" + state.Path.ValueString())
	state.Reference = types.StringValue("@" + state.Path.ValueString())
	return nil
}

// save PUTs the planned package and re-reads it, because PUT returns only the name.
func (r *packageResource) save(ctx context.Context, plan *packageModel, verb string) error {
	bucket, p := plan.Bucket.ValueString(), plan.Path.ValueString()
	body, err := packageToAPI(ctx, *plan)
	if err != nil {
		return err
	}
	if err := r.client.SavePackage(ctx, bucket, p, body); err != nil {
		return fmt.Errorf("failed to %s package: %w", verb, err)
	}
	saved, err := r.client.GetPackage(ctx, bucket, p)
	if err != nil {
		return fmt.Errorf("failed to read %sd package: %w", verb, err)
	}
	if saved == nil {
		return fmt.Errorf("package not found after %s: the API returned success but the package could not be read", verb)
	}
	return setPackageState(ctx, plan, saved)
}

func (r *packageResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var plan packageModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}
	if err := r.save(ctx, &plan, "create"); err != nil {
		resp.Diagnostics.AddError("Failed to create package", err.Error())
		return
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

func (r *packageResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state packageModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	api, err := r.client.GetPackage(ctx, state.Bucket.ValueString(), state.Path.ValueString())
	if err != nil {
		resp.Diagnostics.AddError("Failed to read package", err.Error())
		return
	}
	if api == nil {
		resp.State.RemoveResource(ctx)
		return
	}
	if err := setPackageState(ctx, &state, api); err != nil {
		resp.Diagnostics.AddError("Failed to read package", err.Error())
		return
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
}

func (r *packageResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var plan packageModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}
	if err := r.save(ctx, &plan, "update"); err != nil {
		resp.Diagnostics.AddError("Failed to update package", err.Error())
		return
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

func (r *packageResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var state packageModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	if err := r.client.DeletePackage(ctx, state.Bucket.ValueString(), state.Path.ValueString()); err != nil {
		resp.Diagnostics.AddError("Failed to delete package", err.Error())
	}
}

func (r *packageResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	parts := strings.SplitN(req.ID, "/", 2)
	if len(parts) != 2 || parts[0] == "" || parts[1] == "" {
		resp.Diagnostics.AddError("Invalid import ID", "Use terraform import aidial_package.example <bucket>/<path>.")
		return
	}
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("id"), req.ID)...)
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("bucket"), parts[0])...)
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("path"), parts[1])...)
}
