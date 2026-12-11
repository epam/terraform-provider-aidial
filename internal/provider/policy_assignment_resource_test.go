package provider

import (
	"context"
	"strings"
	"testing"

	"github.com/epam/terraform-provider-aidial/internal/client"
	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-go/tftypes"
)

// newAssignmentPlan is a plan of an assignment of the given policy, with the
// computed attributes unknown and everything else null.
func newAssignmentPlan(p, policy string) policyAssignmentModel {
	return policyAssignmentModel{
		ID: types.StringUnknown(), Bucket: types.StringValue("platform"), Path: types.StringValue(p),
		CostObject: types.StringUnknown(),
		policyAssignmentBody: policyAssignmentBody{
			Policy: types.StringValue(policy), Subject: types.ListNull(policySubjectType),
			Description: types.StringNull(), Ticket: types.StringNull(), Source: types.StringNull(),
			DisplayName: types.StringNull(), ExpiresAt: types.StringNull(), AttachedTo: types.StringNull(),
		},
	}
}

func assignmentState(t *testing.T, model policyAssignmentModel) tfsdk.State {
	t.Helper()
	ctx := context.Background()
	schema := policyAssignmentResourceSchema().Schema
	state := tfsdk.State{Schema: schema, Raw: tftypes.NewValue(schema.Type().TerraformType(ctx), nil)}
	if diags := state.Set(ctx, &model); diags.HasError() {
		t.Fatalf("state: %v", diags)
	}
	return state
}

func runAssignmentCreate(t *testing.T, r *policyAssignmentResource, plan policyAssignmentModel) (*resource.CreateResponse, policyAssignmentModel) {
	t.Helper()
	ctx := context.Background()
	schema := policyAssignmentResourceSchema().Schema
	req := resource.CreateRequest{Plan: tfsdk.Plan{Schema: schema, Raw: tftypes.NewValue(schema.Type().TerraformType(ctx), nil)}}
	if diags := req.Plan.Set(ctx, &plan); diags.HasError() {
		t.Fatalf("plan: %v", diags)
	}
	resp := &resource.CreateResponse{State: tfsdk.State{Schema: schema, Raw: tftypes.NewValue(schema.Type().TerraformType(ctx), nil)}}
	r.Create(ctx, req, resp)
	var state policyAssignmentModel
	if !resp.Diagnostics.HasError() {
		if diags := resp.State.Get(ctx, &state); diags.HasError() {
			t.Fatalf("state: %v", diags)
		}
	}
	return resp, state
}

func runAssignmentRead(t *testing.T, r *policyAssignmentResource, prior policyAssignmentModel) (*resource.ReadResponse, policyAssignmentModel) {
	t.Helper()
	ctx := context.Background()
	state := assignmentState(t, prior)
	resp := &resource.ReadResponse{State: state}
	r.Read(ctx, resource.ReadRequest{State: state}, resp)
	var out policyAssignmentModel
	if !resp.Diagnostics.HasError() && !resp.State.Raw.IsNull() {
		if diags := resp.State.Get(ctx, &out); diags.HasError() {
			t.Fatalf("state: %v", diags)
		}
	}
	return resp, out
}

func TestPolicyAssignmentSendsCostObjectFromPath(t *testing.T) {
	core := newFakePolicyCore()
	c := core.client(t)
	if resp, _ := runPolicyCreate(t, &policyResource{client: c}, budgetPlan(t, "bud")); resp.Diagnostics.HasError() {
		t.Fatal(resp.Diagnostics)
	}
	r := &policyAssignmentResource{client: c}

	plan := newAssignmentPlan("proj1/a1", "bud")
	rules, diags := types.ListValueFrom(context.Background(), policySubjectType, []ruleModel{
		{Function: types.StringValue("TRUE"), Source: types.StringValue("sub"), Targets: types.ListNull(types.StringType)},
	})
	if diags.HasError() {
		t.Fatal(diags)
	}
	plan.Subject = rules
	plan.Description = types.StringValue("d")
	plan.Ticket = types.StringValue("T-1")
	plan.Source = types.StringValue("manual")
	plan.DisplayName = types.StringValue("A")
	plan.ExpiresAt = types.StringValue("2030-01-01T02:00:00+02:00")

	resp, state := runAssignmentCreate(t, r, plan)
	if resp.Diagnostics.HasError() {
		t.Fatalf("create: %v", resp.Diagnostics)
	}

	body := core.sent(t, "/v1/policy_assignments/platform/proj1/a1")
	if body["costObject"] != "proj1" || body["policy"] != "bud" {
		t.Errorf("costObject must come from the path folder: %v", body)
	}
	for _, key := range []string{"id", "attachedTo"} {
		if _, ok := body[key]; ok {
			t.Errorf("%s must not be sent: %v", key, body)
		}
	}
	for key, want := range map[string]string{"description": "d", "ticket": "T-1", "source": "manual", "displayName": "A"} {
		if body[key] != want {
			t.Errorf("%s = %v, want %s", key, body[key], want)
		}
	}
	if state.ID.ValueString() != "platform/proj1/a1" || state.CostObject.ValueString() != "proj1" {
		t.Errorf("id=%v cost_object=%v", state.ID, state.CostObject)
	}
	if !state.Subject.Equal(plan.Subject) || state.ExpiresAt.ValueString() != "2030-01-01T02:00:00+02:00" {
		t.Errorf("subject/expires_at must read back unchanged: %v / %v", state.Subject, state.ExpiresAt)
	}

	_, again := runAssignmentRead(t, r, state)
	if again.CostObject.ValueString() != "proj1" || !again.Subject.Equal(state.Subject) || !again.ExpiresAt.Equal(state.ExpiresAt) {
		t.Errorf("read changed state: %+v vs %+v", again, state)
	}
}

func TestPolicyAssignmentExpiresAtKeepsEquivalentPriorText(t *testing.T) {
	api := newAssignmentPlan("proj1/a1", "bud")
	prior := api.policyAssignmentBody
	prior.ExpiresAt = types.StringValue("2030-01-01T02:00:00+02:00")

	zulu := "2030-01-01T00:00:00Z"
	body, diags := policyAssignmentFromAPI(context.Background(), prior, apiAssignment("bud", &zulu))
	if diags.HasError() {
		t.Fatal(diags)
	}
	if body.ExpiresAt.ValueString() != prior.ExpiresAt.ValueString() {
		t.Errorf("the same instant must keep the configured text, got %v", body.ExpiresAt)
	}

	later := "2031-01-01T00:00:00Z"
	body, _ = policyAssignmentFromAPI(context.Background(), prior, apiAssignment("bud", &later))
	if body.ExpiresAt.ValueString() != later {
		t.Errorf("a different instant must show the API value, got %v", body.ExpiresAt)
	}
}

func TestPolicyAssignmentUnknownPolicyReachesUser(t *testing.T) {
	core := newFakePolicyCore()
	r := &policyAssignmentResource{client: core.client(t)}
	resp, _ := runAssignmentCreate(t, r, newAssignmentPlan("proj1/a1", "nope"))
	if !resp.Diagnostics.HasError() {
		t.Fatal("an assignment of an unknown policy must fail")
	}
	if detail := resp.Diagnostics.Errors()[0].Detail(); !strings.Contains(detail, "422") || !strings.Contains(detail, "Policy 'nope' does not exist") {
		t.Errorf("Core's message must be shown: %q", detail)
	}
}

func TestPolicyAssignmentReadRemovesMissing(t *testing.T) {
	core := newFakePolicyCore()
	r := &policyAssignmentResource{client: core.client(t)}
	prior := newAssignmentPlan("proj1/gone", "bud")
	prior.ID = types.StringValue("platform/proj1/gone")
	prior.CostObject = types.StringValue("proj1")
	resp, _ := runAssignmentRead(t, r, prior)
	if resp.Diagnostics.HasError() || !resp.State.Raw.IsNull() {
		t.Fatalf("an assignment that is gone must leave state: %v", resp.Diagnostics)
	}
}

func TestPolicyAssignmentImportSetsCostObjectOnRead(t *testing.T) {
	ctx := context.Background()
	core := newFakePolicyCore()
	c := core.client(t)
	if resp, _ := runPolicyCreate(t, &policyResource{client: c}, budgetPlan(t, "bud")); resp.Diagnostics.HasError() {
		t.Fatal(resp.Diagnostics)
	}
	r := &policyAssignmentResource{client: c}
	if resp, _ := runAssignmentCreate(t, r, newAssignmentPlan("proj1/a1", "bud")); resp.Diagnostics.HasError() {
		t.Fatal(resp.Diagnostics)
	}

	schema := policyAssignmentResourceSchema().Schema
	resp := &resource.ImportStateResponse{State: tfsdk.State{Schema: schema, Raw: tftypes.NewValue(schema.Type().TerraformType(ctx), nil)}}
	r.ImportState(ctx, resource.ImportStateRequest{ID: "platform/proj1/a1"}, resp)
	if resp.Diagnostics.HasError() {
		t.Fatalf("import: %v", resp.Diagnostics)
	}
	var bucket, p types.String
	resp.State.GetAttribute(ctx, path.Root("bucket"), &bucket)
	resp.State.GetAttribute(ctx, path.Root("path"), &p)
	if bucket.ValueString() != "platform" || p.ValueString() != "proj1/a1" {
		t.Fatalf("bucket=%v path=%v", bucket, p)
	}

	// The Read after the import fills in everything else, cost_object included.
	read := &resource.ReadResponse{State: resp.State}
	r.Read(ctx, resource.ReadRequest{State: resp.State}, read)
	if read.Diagnostics.HasError() {
		t.Fatalf("read after import: %v", read.Diagnostics)
	}
	var cost, policy types.String
	read.State.GetAttribute(ctx, path.Root("cost_object"), &cost)
	read.State.GetAttribute(ctx, path.Root("policy"), &policy)
	if cost.ValueString() != "proj1" || policy.ValueString() != "bud" {
		t.Errorf("cost_object=%v policy=%v", cost, policy)
	}

	bad := &resource.ImportStateResponse{State: resp.State}
	r.ImportState(ctx, resource.ImportStateRequest{ID: "platform"}, bad)
	if !bad.Diagnostics.HasError() {
		t.Error("an ID without a path must fail")
	}
}

func TestPolicyAssignmentDataSource(t *testing.T) {
	ctx := context.Background()
	core := newFakePolicyCore()
	c := core.client(t)
	if resp, _ := runPolicyCreate(t, &policyResource{client: c}, budgetPlan(t, "bud")); resp.Diagnostics.HasError() {
		t.Fatal(resp.Diagnostics)
	}
	plan := newAssignmentPlan("proj1/a1", "bud")
	plan.Ticket = types.StringValue("T-1")
	if resp, _ := runAssignmentCreate(t, &policyAssignmentResource{client: c}, plan); resp.Diagnostics.HasError() {
		t.Fatal(resp.Diagnostics)
	}

	d := &policyAssignmentDataSource{client: c}
	var sresp datasource.SchemaResponse
	d.Schema(ctx, datasource.SchemaRequest{}, &sresp)
	read := func(p string) *datasource.ReadResponse {
		raw := tftypes.NewValue(sresp.Schema.Type().TerraformType(ctx), nil)
		model := newAssignmentPlan(p, "")
		model.Policy = types.StringNull()
		state := tfsdk.State{Schema: sresp.Schema, Raw: raw}
		if diags := state.Set(ctx, &model); diags.HasError() {
			t.Fatal(diags)
		}
		resp := &datasource.ReadResponse{State: tfsdk.State{Schema: sresp.Schema, Raw: raw}}
		d.Read(ctx, datasource.ReadRequest{Config: tfsdk.Config{Schema: sresp.Schema, Raw: state.Raw}}, resp)
		return resp
	}

	found := read("proj1/a1")
	if found.Diagnostics.HasError() {
		t.Fatalf("found: %v", found.Diagnostics)
	}
	var got policyAssignmentModel
	if diags := found.State.Get(ctx, &got); diags.HasError() {
		t.Fatal(diags)
	}
	if got.ID.ValueString() != "platform/proj1/a1" || got.CostObject.ValueString() != "proj1" || got.Policy.ValueString() != "bud" || got.Ticket.ValueString() != "T-1" {
		t.Errorf("data source state = %+v", got)
	}

	missing := read("proj1/nope")
	if !missing.Diagnostics.HasError() {
		t.Fatal("a missing assignment must be an error")
	}
	if detail := missing.Diagnostics.Errors()[0].Detail(); !strings.Contains(detail, "platform") || !strings.Contains(detail, "proj1/nope") {
		t.Errorf("the error must name bucket and path: %q", detail)
	}
}

func apiAssignment(policy string, expiresAt *string) *client.PolicyAssignment {
	return &client.PolicyAssignment{Policy: &policy, ExpiresAt: expiresAt}
}
