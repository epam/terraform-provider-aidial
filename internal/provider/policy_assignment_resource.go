package provider

import (
	"context"
	"time"

	"github.com/epam/terraform-provider-aidial/internal/client"
	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

var (
	_ resource.Resource                = &policyAssignmentResource{}
	_ resource.ResourceWithImportState = &policyAssignmentResource{}
)

type policyAssignmentResource struct {
	client *client.Client
}

// policyAssignmentModel is the state of aidial_policy_assignment and of the
// aidial_policy_assignment data source.
type policyAssignmentModel struct {
	ID         types.String `tfsdk:"id"`
	Bucket     types.String `tfsdk:"bucket"`
	Path       types.String `tfsdk:"path"`
	CostObject types.String `tfsdk:"cost_object"`

	policyAssignmentBody
}

// policyAssignmentBody holds every attribute of an assignment except its
// identity. The resource and the data source share it.
type policyAssignmentBody struct {
	Policy      types.String `tfsdk:"policy"`
	Subject     types.List   `tfsdk:"subject"`
	Description types.String `tfsdk:"description"`
	Ticket      types.String `tfsdk:"ticket"`
	Source      types.String `tfsdk:"source"`
	DisplayName types.String `tfsdk:"display_name"`
	ExpiresAt   types.String `tfsdk:"expires_at"`
	AttachedTo  types.String `tfsdk:"attached_to"`
}

func (r *policyAssignmentResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_policy_assignment"
}

func (r *policyAssignmentResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	str := func(description string) schema.StringAttribute {
		return schema.StringAttribute{Optional: true, Description: description}
	}
	resp.Schema = schema.Schema{
		MarkdownDescription: "Manages a policy assignment in DIAL Core (`PUT /v1/policy_assignments/{bucket}/{path}`): it applies a policy to a cost object, optionally for selected callers and until a date. " + policyPreviewNote + " " +
			"The `path` is `<costObject>/<id>`. DIAL Core requires the assignment to carry its cost object, so the provider sends the folder of the `path` as `costObject`. " +
			"DIAL Core answers 422 when neither the policy nor the assignment pins a `subject`.",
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
				Validators:    []validator.String{policyAssignmentPathValidation()},
				PlanModifiers: []planmodifier.String{stringplanmodifier.RequiresReplace()},
				Description:   "Assignment path inside the bucket: `<costObject>/<id>`, exactly two non-empty parts.",
			},
			"cost_object": schema.StringAttribute{
				Computed:      true,
				PlanModifiers: []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
				Description:   "The cost object the assignment belongs to: the first part of `path`.",
			},
			"policy": schema.StringAttribute{
				Required:    true,
				Validators:  []validator.String{stringvalidator.LengthAtLeast(1)},
				Description: "Path of the policy to apply, for example `aidial_policy.budget.path`. The policy must exist; DIAL Core answers 422 otherwise.",
			},
			"subject": policySubjectResourceAttribute(
				"Rules selecting the callers the assignment applies to. Needed unless the policy pins its own subject; DIAL Core answers 422 when neither does. DIAL Core rejects an empty list.",
			),
			"description":  str("Free-form description."),
			"ticket":       str("Reference to the ticket that requested the assignment."),
			"source":       str("Where the assignment came from, for example `manual`."),
			"display_name": str("Human-readable name."),
			"expires_at": schema.StringAttribute{
				Optional:    true,
				Validators:  []validator.String{rfc3339Validator{}},
				Description: "When the assignment stops applying: an RFC 3339 date-time with an offset, for example `2027-01-01T00:00:00Z`.",
			},
			"attached_to": str("Path of the budget assignment, `<costObject>/<id>`, that a cap assignment is attached to. DIAL Core checks that it is a budget of the same cost object."),
		},
	}
}

func (r *policyAssignmentResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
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

// policyAssignmentToAPI builds the request body. Null and unknown attributes
// are not sent. The client adds costObject from the path.
func policyAssignmentToAPI(ctx context.Context, body policyAssignmentBody) (*client.PolicyAssignment, diag.Diagnostics) {
	subject, diags := policySubjectToAPI(ctx, body.Subject)
	return &client.PolicyAssignment{
		Policy:      stringPointer(body.Policy),
		Subject:     subject,
		Description: stringPointer(body.Description),
		Ticket:      stringPointer(body.Ticket),
		Source:      stringPointer(body.Source),
		DisplayName: stringPointer(body.DisplayName),
		ExpiresAt:   stringPointer(body.ExpiresAt),
		AttachedTo:  stringPointer(body.AttachedTo),
	}, diags
}

// sameInstant reports whether two RFC 3339 strings name the same moment.
func sameInstant(a, b string) bool {
	ta, errA := time.Parse(time.RFC3339, a)
	tb, errB := time.Parse(time.RFC3339, b)
	return errA == nil && errB == nil && ta.Equal(tb)
}

// policyAssignmentFromAPI maps the API assignment to state. Absent fields are
// null. A date-time that names the same moment as the prior value keeps the
// prior text, so a different offset or precision does not plan a change.
func policyAssignmentFromAPI(ctx context.Context, prior policyAssignmentBody, api *client.PolicyAssignment) (policyAssignmentBody, diag.Diagnostics) {
	subject, diags := policySubjectFromAPI(ctx, prior.Subject, api.Subject)
	out := policyAssignmentBody{
		Policy:      stringValue(api.Policy),
		Subject:     subject,
		Description: stringValue(api.Description),
		Ticket:      stringValue(api.Ticket),
		Source:      stringValue(api.Source),
		DisplayName: stringValue(api.DisplayName),
		ExpiresAt:   stringValue(api.ExpiresAt),
		AttachedTo:  stringValue(api.AttachedTo),
	}
	if api.ExpiresAt != nil && !prior.ExpiresAt.IsNull() && !prior.ExpiresAt.IsUnknown() &&
		sameInstant(prior.ExpiresAt.ValueString(), *api.ExpiresAt) {
		out.ExpiresAt = prior.ExpiresAt
	}
	return out, diags
}

func (r *policyAssignmentResource) save(ctx context.Context, plan *policyAssignmentModel, action string, diags *diag.Diagnostics) bool {
	bucket, p := plan.Bucket.ValueString(), plan.Path.ValueString()

	body, d := policyAssignmentToAPI(ctx, plan.policyAssignmentBody)
	diags.Append(d...)
	if diags.HasError() {
		return false
	}

	if err := r.client.SavePolicyAssignment(ctx, bucket, p, body); err != nil {
		diags.AddError("Failed to "+action+" policy assignment", err.Error())
		return false
	}

	saved, err := r.client.GetPolicyAssignment(ctx, bucket, p)
	if err != nil {
		diags.AddError("Failed to read policy assignment after "+action, err.Error())
		return false
	}
	if saved == nil {
		diags.AddError("Policy assignment not found after "+action, "The API returned success but the policy assignment could not be read.")
		return false
	}

	mapped, d := policyAssignmentFromAPI(ctx, plan.policyAssignmentBody, saved)
	diags.Append(d...)
	if diags.HasError() {
		return false
	}
	plan.policyAssignmentBody = mapped
	plan.ID = types.StringValue(bucket + "/" + p)
	plan.CostObject = types.StringValue(costObjectOf(p))
	return true
}

func (r *policyAssignmentResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var plan policyAssignmentModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}
	if r.save(ctx, &plan, "create", &resp.Diagnostics) {
		resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
	}
}

func (r *policyAssignmentResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state policyAssignmentModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	api, err := r.client.GetPolicyAssignment(ctx, state.Bucket.ValueString(), state.Path.ValueString())
	if err != nil {
		resp.Diagnostics.AddError("Failed to read policy assignment", err.Error())
		return
	}
	if api == nil {
		resp.State.RemoveResource(ctx)
		return
	}

	mapped, d := policyAssignmentFromAPI(ctx, state.policyAssignmentBody, api)
	resp.Diagnostics.Append(d...)
	if resp.Diagnostics.HasError() {
		return
	}
	state.policyAssignmentBody = mapped
	state.CostObject = types.StringValue(costObjectOf(state.Path.ValueString()))
	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
}

func (r *policyAssignmentResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var plan policyAssignmentModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}
	if r.save(ctx, &plan, "update", &resp.Diagnostics) {
		resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
	}
}

func (r *policyAssignmentResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var state policyAssignmentModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	if err := r.client.DeletePolicyAssignment(ctx, state.Bucket.ValueString(), state.Path.ValueString()); err != nil {
		resp.Diagnostics.AddError("Failed to delete policy assignment", err.Error())
	}
}

// ImportState takes <bucket>/<path>. cost_object is filled by the Read that
// follows the import.
func (r *policyAssignmentResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	policyImportState(ctx, "aidial_policy_assignment", req, resp)
}
