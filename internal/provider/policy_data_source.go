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
	_ datasource.DataSource = &policyDataSource{}
	_ datasource.DataSource = &policyAssignmentDataSource{}
)

// policyDataSource reads an API-managed policy by bucket and path.
type policyDataSource struct{ client *client.Client }

func (d *policyDataSource) Metadata(_ context.Context, req datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_policy"
}

func (d *policyDataSource) Schema(_ context.Context, _ datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	resp.Schema = schema.Schema{
		MarkdownDescription: "Looks up a DIAL Core policy (`GET /v1/policies/{bucket}/{path}`) without managing it. " + policyPreviewNote,
		Attributes: map[string]schema.Attribute{
			"id":     schema.StringAttribute{Computed: true, Description: "Identifier in the form <bucket>/<path>."},
			"bucket": schema.StringAttribute{Required: true, Validators: []validator.String{stringvalidator.OneOf(platformBucket)}, Description: "DIAL bucket. Must be \"platform\"."},
			"path":   schema.StringAttribute{Required: true, Validators: []validator.String{policyPathValidation()}, Description: "Policy path: `<name>` or `<costObject>/<name>`."},

			"kind":     schema.StringAttribute{Computed: true, Description: "Policy kind: `budget` or `cap`."},
			"quantity": schema.StringAttribute{Computed: true, Description: "What is counted: `cost`, `tokens` or `requests`."},
			"per":      schema.ListAttribute{Computed: true, ElementType: types.StringType, Description: "How the amount is split: any of `subject` and `object`."},
			"object":   schema.SetAttribute{Computed: true, ElementType: types.StringType, Description: "Deployments the policy applies to; `[\"*\"]` means all."},
			"cost": schema.SingleNestedAttribute{
				Computed:    true,
				Description: "The amount per window.",
				Attributes: map[string]schema.Attribute{
					"day":   schema.Float64Attribute{Computed: true, Description: "Amount per day."},
					"month": schema.Float64Attribute{Computed: true, Description: "Amount per month."},
				},
			},
			"priority":     schema.Int64Attribute{Computed: true, Description: "Order in which budgets pay."},
			"display_name": schema.StringAttribute{Computed: true, Description: "Human-readable name."},
			"subject":      policySubjectDataSourceAttribute("Rules selecting the callers the policy applies to."),
		},
	}
}

func (d *policyDataSource) Configure(_ context.Context, req datasource.ConfigureRequest, resp *datasource.ConfigureResponse) {
	if c := configureDataSourceClient(req, resp); c != nil {
		d.client = c
	}
}

func (d *policyDataSource) Read(ctx context.Context, req datasource.ReadRequest, resp *datasource.ReadResponse) {
	var state policyModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	bucket, p := state.Bucket.ValueString(), state.Path.ValueString()
	api, err := d.client.GetPolicy(ctx, bucket, p)
	if err != nil {
		resp.Diagnostics.AddError("Failed to read policy", err.Error())
		return
	}
	if api == nil {
		resp.Diagnostics.AddError("Policy not found", "No policy exists at bucket \""+bucket+"\", path \""+p+"\".")
		return
	}

	mapped, diags := policyFromAPI(ctx, policyBody{}, api)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}
	state.policyBody = mapped
	state.ID = types.StringValue(bucket + "/" + p)
	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
}

// policyAssignmentDataSource reads an API-managed policy assignment by bucket and path.
type policyAssignmentDataSource struct{ client *client.Client }

func (d *policyAssignmentDataSource) Metadata(_ context.Context, req datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_policy_assignment"
}

func (d *policyAssignmentDataSource) Schema(_ context.Context, _ datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	str := func(description string) schema.StringAttribute {
		return schema.StringAttribute{Computed: true, Description: description}
	}
	resp.Schema = schema.Schema{
		MarkdownDescription: "Looks up a DIAL Core policy assignment (`GET /v1/policy_assignments/{bucket}/{path}`) without managing it. " + policyPreviewNote,
		Attributes: map[string]schema.Attribute{
			"id":     str("Identifier in the form <bucket>/<path>."),
			"bucket": schema.StringAttribute{Required: true, Validators: []validator.String{stringvalidator.OneOf(platformBucket)}, Description: "DIAL bucket. Must be \"platform\"."},
			"path":   schema.StringAttribute{Required: true, Validators: []validator.String{policyAssignmentPathValidation()}, Description: "Assignment path: `<costObject>/<id>`."},

			"cost_object":  str("The cost object the assignment belongs to: the first part of `path`."),
			"policy":       str("Path of the applied policy."),
			"subject":      policySubjectDataSourceAttribute("Rules selecting the callers the assignment applies to."),
			"description":  str("Free-form description."),
			"ticket":       str("Reference to the ticket that requested the assignment."),
			"source":       str("Where the assignment came from."),
			"display_name": str("Human-readable name."),
			"expires_at":   str("When the assignment stops applying (RFC 3339)."),
			"attached_to":  str("Path of the budget assignment a cap assignment is attached to."),
		},
	}
}

func (d *policyAssignmentDataSource) Configure(_ context.Context, req datasource.ConfigureRequest, resp *datasource.ConfigureResponse) {
	if c := configureDataSourceClient(req, resp); c != nil {
		d.client = c
	}
}

func (d *policyAssignmentDataSource) Read(ctx context.Context, req datasource.ReadRequest, resp *datasource.ReadResponse) {
	var state policyAssignmentModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	bucket, p := state.Bucket.ValueString(), state.Path.ValueString()
	api, err := d.client.GetPolicyAssignment(ctx, bucket, p)
	if err != nil {
		resp.Diagnostics.AddError("Failed to read policy assignment", err.Error())
		return
	}
	if api == nil {
		resp.Diagnostics.AddError("Policy assignment not found", "No policy assignment exists at bucket \""+bucket+"\", path \""+p+"\".")
		return
	}

	mapped, diags := policyAssignmentFromAPI(ctx, policyAssignmentBody{}, api)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}
	state.policyAssignmentBody = mapped
	state.ID = types.StringValue(bucket + "/" + p)
	state.CostObject = types.StringValue(costObjectOf(p))
	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
}
