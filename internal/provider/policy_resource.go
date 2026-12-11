package provider

import (
	"context"
	"slices"

	"github.com/epam/terraform-provider-aidial/internal/client"
	"github.com/hashicorp/terraform-plugin-framework-validators/listvalidator"
	"github.com/hashicorp/terraform-plugin-framework-validators/setvalidator"
	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

var (
	_ resource.Resource                   = &policyResource{}
	_ resource.ResourceWithImportState    = &policyResource{}
	_ resource.ResourceWithValidateConfig = &policyResource{}
)

type policyResource struct {
	client *client.Client
}

// policyModel is the state of aidial_policy and of the aidial_policy data source.
type policyModel struct {
	ID     types.String `tfsdk:"id"`
	Bucket types.String `tfsdk:"bucket"`
	Path   types.String `tfsdk:"path"`

	policyBody
}

// policyBody holds every attribute of a policy except its identity. The
// resource and the data source share it.
type policyBody struct {
	Kind        types.String `tfsdk:"kind"`
	Quantity    types.String `tfsdk:"quantity"`
	Per         types.List   `tfsdk:"per"`
	Object      types.Set    `tfsdk:"object"`
	Cost        types.Object `tfsdk:"cost"`
	Priority    types.Int64  `tfsdk:"priority"`
	DisplayName types.String `tfsdk:"display_name"`
	Subject     types.List   `tfsdk:"subject"`
}

type policyCostModel struct {
	Day   types.Float64 `tfsdk:"day"`
	Month types.Float64 `tfsdk:"month"`
}

func (r *policyResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_policy"
}

func (r *policyResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		MarkdownDescription: "Manages a policy in DIAL Core (`PUT /v1/policies/{bucket}/{path}`): a budget or a cap on the spend of a cost object. " + policyPreviewNote + " " +
			"A `path` of `<name>` is an organization-wide policy and `<costObject>/<name>` is a project policy of that cost object. " +
			"DIAL Core derives the policy's `id` and cost object from the path, so neither is an attribute. " +
			"A policy cannot be deleted while an assignment references it. " +
			"`broker`, `harness` and `packages` are not supported yet by DIAL Core and are not modelled, and policy packages are not managed by this provider, so an `object` entry of the form `@<package>` works only for a package created outside Terraform.",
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
				Validators:    []validator.String{policyPathValidation()},
				PlanModifiers: []planmodifier.String{stringplanmodifier.RequiresReplace()},
				Description:   "Policy path inside the bucket: `<name>`, or `<costObject>/<name>` for a project policy. At most one folder level.",
			},
			"kind": schema.StringAttribute{
				Required:    true,
				Validators:  []validator.String{stringvalidator.OneOf(policyKinds...)},
				Description: "Policy kind: `budget` (pays for the requests it matches, needs a `priority`) or `cap` (limits spend, has no `priority`).",
			},
			"quantity": schema.StringAttribute{
				Required:    true,
				Validators:  []validator.String{stringvalidator.OneOf(policyQuantities...)},
				Description: "What is counted: `cost`, `tokens` or `requests`. DIAL Core 0.51.0 accepts only `cost` for a budget or a cap and answers 422 otherwise; the provider does not check that.",
			},
			"per": schema.ListAttribute{
				Required:    true,
				ElementType: types.StringType,
				Validators:  []validator.List{listvalidator.ValueStringsAre(stringvalidator.OneOf(policyPerValues...))},
				Description: "How the amount is split: `[]` (one amount for everybody), `[\"subject\"]`, `[\"object\"]` or `[\"subject\", \"object\"]`, in that order.",
			},
			"object": schema.SetAttribute{
				Required:    true,
				ElementType: types.StringType,
				Validators:  []validator.Set{setvalidator.SizeAtLeast(1)},
				Description: "Deployments the policy applies to: deployment names, `@<package>` references, or the single element `*` for all. A set, because DIAL Core returns the names sorted. DIAL Core rejects an empty set.",
			},
			"cost": schema.SingleNestedAttribute{
				Required:    true,
				Description: "The amount per window. Set at least one of `day` and `month`.",
				Attributes: map[string]schema.Attribute{
					"day":   schema.Float64Attribute{Optional: true, Description: "Amount per day."},
					"month": schema.Float64Attribute{Optional: true, Description: "Amount per month."},
				},
			},
			"priority": schema.Int64Attribute{
				Optional:    true,
				Description: "Order in which budgets pay. Required for a `budget` and not allowed for a `cap`. DIAL Core answers 409 when two budgets of a cost object tie.",
			},
			"display_name": schema.StringAttribute{Optional: true, Description: "Human-readable name."},
			"subject": policySubjectResourceAttribute(
				"Rules selecting the callers the policy applies to. Rules are combined by DIAL Core; to match everybody use `{ source = \"sub\", function = \"TRUE\" }`. DIAL Core rejects an empty list.",
			),
		},
	}
}

func (r *policyResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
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

// ValidateConfig checks the rules DIAL Core states in its API contract: the
// order of `per`, `cost` needing an amount, and `priority` following `kind`.
// Everything else (for example `quantity`) is left to DIAL Core's 422.
func (r *policyResource) ValidateConfig(ctx context.Context, req resource.ValidateConfigRequest, resp *resource.ValidateConfigResponse) {
	var config policyModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &config)...)
	if resp.Diagnostics.HasError() {
		return
	}

	if !config.Kind.IsNull() && !config.Kind.IsUnknown() && !config.Priority.IsUnknown() {
		switch {
		case config.Kind.ValueString() == policyKindBudget && config.Priority.IsNull():
			resp.Diagnostics.AddAttributeError(path.Root("priority"), "Missing priority", "A budget needs a priority, which orders the budgets that pay for a request.")
		case config.Kind.ValueString() == policyKindCap && !config.Priority.IsNull():
			resp.Diagnostics.AddAttributeError(path.Root("priority"), "Unexpected priority", "A cap has no priority: it never pays, so nothing is ordered. Remove priority or use kind = \"budget\".")
		}
	}

	if !config.Per.IsNull() && !config.Per.IsUnknown() {
		var per []types.String
		resp.Diagnostics.Append(config.Per.ElementsAs(ctx, &per, false)...)
		values := make([]string, 0, len(per))
		known := true
		for _, p := range per {
			if p.IsUnknown() || p.IsNull() {
				known = false
				break
			}
			values = append(values, p.ValueString())
		}
		if known && !isAllowedPer(values) {
			resp.Diagnostics.AddAttributeError(path.Root("per"), "Unsupported per",
				"per must be [], [\"subject\"], [\"object\"] or [\"subject\", \"object\"], in that order.")
		}
	}

	if !config.Cost.IsNull() && !config.Cost.IsUnknown() {
		var cost policyCostModel
		resp.Diagnostics.Append(config.Cost.As(ctx, &cost, defaultObjectAsOptions)...)
		if !resp.Diagnostics.HasError() && cost.Day.IsNull() && cost.Month.IsNull() {
			resp.Diagnostics.AddAttributeError(path.Root("cost"), "Empty cost", "cost must set at least one of day and month.")
		}
	}
}

func isAllowedPer(values []string) bool {
	for _, allowed := range [][]string{{}, {"subject"}, {"object"}, {"subject", "object"}} {
		if slices.Equal(values, allowed) {
			return true
		}
	}
	return false
}

// policyToAPI builds the request body. Null and unknown attributes are not
// sent; a configured empty `per` is sent as [].
func policyToAPI(ctx context.Context, body policyBody) (*client.Policy, diag.Diagnostics) {
	var diags diag.Diagnostics
	out := &client.Policy{
		Kind:        stringPointer(body.Kind),
		Quantity:    stringPointer(body.Quantity),
		Priority:    int64Pointer(body.Priority),
		DisplayName: stringPointer(body.DisplayName),
	}

	if !body.Per.IsNull() && !body.Per.IsUnknown() {
		per := []string{}
		diags.Append(body.Per.ElementsAs(ctx, &per, false)...)
		out.Per = &per
	}
	if !body.Object.IsNull() && !body.Object.IsUnknown() {
		objects := []string{}
		diags.Append(body.Object.ElementsAs(ctx, &objects, false)...)
		slices.Sort(objects)
		out.Object = objects
	}
	if !body.Cost.IsNull() && !body.Cost.IsUnknown() {
		var cost policyCostModel
		diags.Append(body.Cost.As(ctx, &cost, defaultObjectAsOptions)...)
		out.Cost = &client.PolicyAmounts{}
		if !cost.Day.IsNull() && !cost.Day.IsUnknown() {
			v := cost.Day.ValueFloat64()
			out.Cost.Day = &v
		}
		if !cost.Month.IsNull() && !cost.Month.IsUnknown() {
			v := cost.Month.ValueFloat64()
			out.Cost.Month = &v
		}
	}
	subject, d := policySubjectToAPI(ctx, body.Subject)
	diags.Append(d...)
	out.Subject = subject
	return out, diags
}

func float64Value(value *float64) types.Float64 {
	if value == nil {
		return types.Float64Null()
	}
	return types.Float64Value(*value)
}

// policyFromAPI maps the API policy to state. Absent collections are null; a
// `per` that Core returns as [] stays an empty list.
func policyFromAPI(ctx context.Context, prior policyBody, api *client.Policy) (policyBody, diag.Diagnostics) {
	var diags diag.Diagnostics
	var d diag.Diagnostics
	out := policyBody{
		Kind:        stringValue(api.Kind),
		Quantity:    stringValue(api.Quantity),
		Priority:    int64Value(api.Priority),
		DisplayName: stringValue(api.DisplayName),
	}

	out.Per = types.ListNull(types.StringType)
	if api.Per != nil {
		out.Per, d = types.ListValueFrom(ctx, types.StringType, *api.Per)
		diags.Append(d...)
	}

	out.Object = types.SetNull(types.StringType)
	if len(api.Object) > 0 {
		out.Object, d = types.SetValueFrom(ctx, types.StringType, []string(api.Object))
		diags.Append(d...)
	}

	out.Cost = types.ObjectNull(policyCostAttrs)
	if api.Cost != nil {
		out.Cost, d = types.ObjectValueFrom(ctx, policyCostAttrs, policyCostModel{
			Day:   float64Value(api.Cost.Day),
			Month: float64Value(api.Cost.Month),
		})
		diags.Append(d...)
	}

	out.Subject, d = policySubjectFromAPI(ctx, prior.Subject, api.Subject)
	diags.Append(d...)
	return out, diags
}

func (r *policyResource) save(ctx context.Context, plan *policyModel, action string, diags *diag.Diagnostics) bool {
	bucket, p := plan.Bucket.ValueString(), plan.Path.ValueString()

	body, d := policyToAPI(ctx, plan.policyBody)
	diags.Append(d...)
	if diags.HasError() {
		return false
	}

	if err := r.client.SavePolicy(ctx, bucket, p, body); err != nil {
		diags.AddError("Failed to "+action+" policy", err.Error())
		return false
	}

	saved, err := r.client.GetPolicy(ctx, bucket, p)
	if err != nil {
		diags.AddError("Failed to read policy after "+action, err.Error())
		return false
	}
	if saved == nil {
		diags.AddError("Policy not found after "+action, "The API returned success but the policy could not be read.")
		return false
	}

	mapped, d := policyFromAPI(ctx, plan.policyBody, saved)
	diags.Append(d...)
	if diags.HasError() {
		return false
	}
	plan.policyBody = mapped
	plan.ID = types.StringValue(bucket + "/" + p)
	return true
}

func (r *policyResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var plan policyModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}
	if r.save(ctx, &plan, "create", &resp.Diagnostics) {
		resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
	}
}

func (r *policyResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state policyModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	api, err := r.client.GetPolicy(ctx, state.Bucket.ValueString(), state.Path.ValueString())
	if err != nil {
		resp.Diagnostics.AddError("Failed to read policy", err.Error())
		return
	}
	if api == nil {
		resp.State.RemoveResource(ctx)
		return
	}

	mapped, d := policyFromAPI(ctx, state.policyBody, api)
	resp.Diagnostics.Append(d...)
	if resp.Diagnostics.HasError() {
		return
	}
	state.policyBody = mapped
	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
}

func (r *policyResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var plan policyModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}
	if r.save(ctx, &plan, "update", &resp.Diagnostics) {
		resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
	}
}

func (r *policyResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var state policyModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	if err := r.client.DeletePolicy(ctx, state.Bucket.ValueString(), state.Path.ValueString()); err != nil {
		resp.Diagnostics.AddError("Failed to delete policy", err.Error())
	}
}

func (r *policyResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	policyImportState(ctx, "aidial_policy", req, resp)
}
