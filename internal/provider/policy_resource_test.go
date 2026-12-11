package provider

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"github.com/epam/terraform-provider-aidial/internal/client"
	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-go/tftypes"
)

// fakePolicyCore imitates the parts of DIAL Core 0.51.0 the policy resources
// depend on, as observed against a real Core: GET adds `id` (the full path),
// a policy that assignments reference cannot be deleted (409), and an
// assignment of an unknown policy is a 422.
type fakePolicyCore struct {
	mu          sync.Mutex
	policies    map[string][]byte
	assignments map[string][]byte
	received    map[string][]byte
	requests    []string
}

func newFakePolicyCore() *fakePolicyCore {
	return &fakePolicyCore{policies: map[string][]byte{}, assignments: map[string][]byte{}, received: map[string][]byte{}}
}

func (f *fakePolicyCore) client(t *testing.T) *client.Client {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		f.mu.Lock()
		defer f.mu.Unlock()
		f.requests = append(f.requests, r.Method+" "+r.URL.EscapedPath())

		var store map[string][]byte
		var id string
		switch {
		case strings.HasPrefix(r.URL.Path, "/v1/policies/platform/"):
			store, id = f.policies, strings.TrimPrefix(r.URL.Path, "/v1/policies/platform/")
		case strings.HasPrefix(r.URL.Path, "/v1/policy_assignments/platform/"):
			store, id = f.assignments, strings.TrimPrefix(r.URL.Path, "/v1/policy_assignments/platform/")
		default:
			w.WriteHeader(http.StatusNotFound)
			return
		}
		isPolicy := strings.HasPrefix(r.URL.Path, "/v1/policies/")

		switch r.Method {
		case http.MethodPut:
			body, _ := io.ReadAll(r.Body)
			var doc map[string]any
			_ = json.Unmarshal(body, &doc)
			if !isPolicy {
				if name, _ := doc["policy"].(string); f.policies[name] == nil {
					w.WriteHeader(http.StatusUnprocessableEntity)
					_, _ = w.Write([]byte("Policy '" + name + "' does not exist"))
					return
				}
			}
			store[id] = body
			f.received[r.URL.Path] = body
			_ = json.NewEncoder(w).Encode(map[string]string{"name": id})
		case http.MethodGet:
			raw, ok := store[id]
			if !ok {
				w.WriteHeader(http.StatusNotFound)
				return
			}
			var doc map[string]any
			_ = json.Unmarshal(raw, &doc)
			doc["id"] = id
			_ = json.NewEncoder(w).Encode(doc)
		case http.MethodDelete:
			if _, ok := store[id]; !ok {
				w.WriteHeader(http.StatusNotFound)
				return
			}
			if isPolicy {
				for _, raw := range f.assignments {
					var doc map[string]any
					_ = json.Unmarshal(raw, &doc)
					if doc["policy"] == id {
						w.WriteHeader(http.StatusConflict)
						_, _ = w.Write([]byte("Policy is referenced by 1 assignment(s)"))
						return
					}
				}
			}
			delete(store, id)
			w.WriteHeader(http.StatusNoContent)
		}
	}))
	t.Cleanup(srv.Close)
	c, err := client.NewClient(srv.URL, client.APIKeyCredentials("k"))
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func (f *fakePolicyCore) sent(t *testing.T, urlPath string) map[string]any {
	t.Helper()
	var doc map[string]any
	if err := json.Unmarshal(f.received[urlPath], &doc); err != nil {
		t.Fatalf("no JSON body was sent to %s: %v", urlPath, err)
	}
	return doc
}

func strList(t *testing.T, values ...string) types.List {
	t.Helper()
	if values == nil {
		values = []string{} // no arguments mean an empty list, not a null one
	}
	list, diags := types.ListValueFrom(context.Background(), types.StringType, values)
	if diags.HasError() {
		t.Fatal(diags)
	}
	return list
}

func strSet(t *testing.T, values ...string) types.Set {
	t.Helper()
	set, diags := types.SetValueFrom(context.Background(), types.StringType, values)
	if diags.HasError() {
		t.Fatal(diags)
	}
	return set
}

func policyResourceSchema() resource.SchemaResponse {
	var resp resource.SchemaResponse
	(&policyResource{}).Schema(context.Background(), resource.SchemaRequest{}, &resp)
	return resp
}

func policyAssignmentResourceSchema() resource.SchemaResponse {
	var resp resource.SchemaResponse
	(&policyAssignmentResource{}).Schema(context.Background(), resource.SchemaRequest{}, &resp)
	return resp
}

func cost(t *testing.T, day, month types.Float64) types.Object {
	t.Helper()
	obj, diags := types.ObjectValueFrom(context.Background(), policyCostAttrs, policyCostModel{Day: day, Month: month})
	if diags.HasError() {
		t.Fatal(diags)
	}
	return obj
}

// capPlan is a plan for a cap: no priority, a daily amount.
func capPlan(t *testing.T, p string) policyModel {
	return policyModel{
		ID: types.StringUnknown(), Bucket: types.StringValue("platform"), Path: types.StringValue(p),
		policyBody: policyBody{
			Kind: types.StringValue("cap"), Quantity: types.StringValue("cost"),
			Per: strList(t), Object: strSet(t, "*"),
			Cost:     cost(t, types.Float64Value(10), types.Float64Null()),
			Priority: types.Int64Null(), DisplayName: types.StringNull(),
			Subject: types.ListNull(policySubjectType),
		},
	}
}

func budgetPlan(t *testing.T, p string) policyModel {
	plan := capPlan(t, p)
	plan.Kind = types.StringValue("budget")
	plan.Priority = types.Int64Value(2)
	plan.Cost = cost(t, types.Float64Null(), types.Float64Value(5.5))
	return plan
}

func policyConfig(t *testing.T, model policyModel) tfsdk.Config {
	t.Helper()
	ctx := context.Background()
	schema := policyResourceSchema().Schema
	state := tfsdk.State{Schema: schema, Raw: tftypes.NewValue(schema.Type().TerraformType(ctx), nil)}
	if diags := state.Set(ctx, &model); diags.HasError() {
		t.Fatalf("config: %v", diags)
	}
	return tfsdk.Config{Schema: schema, Raw: state.Raw}
}

func runPolicyCreate(t *testing.T, r *policyResource, plan policyModel) (*resource.CreateResponse, policyModel) {
	t.Helper()
	ctx := context.Background()
	schema := policyResourceSchema().Schema
	req := resource.CreateRequest{Plan: tfsdk.Plan{Schema: schema, Raw: tftypes.NewValue(schema.Type().TerraformType(ctx), nil)}}
	if diags := req.Plan.Set(ctx, &plan); diags.HasError() {
		t.Fatalf("plan: %v", diags)
	}
	resp := &resource.CreateResponse{State: tfsdk.State{Schema: schema, Raw: tftypes.NewValue(schema.Type().TerraformType(ctx), nil)}}
	r.Create(ctx, req, resp)
	var state policyModel
	if !resp.Diagnostics.HasError() {
		if diags := resp.State.Get(ctx, &state); diags.HasError() {
			t.Fatalf("state: %v", diags)
		}
	}
	return resp, state
}

func policyState(t *testing.T, model policyModel) tfsdk.State {
	t.Helper()
	ctx := context.Background()
	schema := policyResourceSchema().Schema
	state := tfsdk.State{Schema: schema, Raw: tftypes.NewValue(schema.Type().TerraformType(ctx), nil)}
	if diags := state.Set(ctx, &model); diags.HasError() {
		t.Fatalf("state: %v", diags)
	}
	return state
}

func runPolicyRead(t *testing.T, r *policyResource, prior policyModel) (*resource.ReadResponse, policyModel) {
	t.Helper()
	ctx := context.Background()
	state := policyState(t, prior)
	resp := &resource.ReadResponse{State: state}
	r.Read(ctx, resource.ReadRequest{State: state}, resp)
	var out policyModel
	if !resp.Diagnostics.HasError() && !resp.State.Raw.IsNull() {
		if diags := resp.State.Get(ctx, &out); diags.HasError() {
			t.Fatalf("state: %v", diags)
		}
	}
	return resp, out
}

func TestPolicySchemasAreValidAndMatch(t *testing.T) {
	ctx := context.Background()
	rs := policyResourceSchema().Schema
	as := policyAssignmentResourceSchema().Schema
	if diags := rs.ValidateImplementation(ctx); diags.HasError() {
		t.Fatalf("policy schema: %v", diags)
	}
	if diags := as.ValidateImplementation(ctx); diags.HasError() {
		t.Fatalf("assignment schema: %v", diags)
	}
	policyState(t, capPlan(t, "p")) // the model matches the schema

	var pds, ads datasource.SchemaResponse
	(&policyDataSource{}).Schema(ctx, datasource.SchemaRequest{}, &pds)
	(&policyAssignmentDataSource{}).Schema(ctx, datasource.SchemaRequest{}, &ads)
	for name, pair := range map[string]struct {
		res map[string]struct{}
		ds  datasource.SchemaResponse
	}{
		"policy":     {attrNames(rs.Attributes), pds},
		"assignment": {attrNames(as.Attributes), ads},
	} {
		if diags := pair.ds.Schema.ValidateImplementation(ctx); diags.HasError() {
			t.Fatalf("%s data source schema: %v", name, diags)
		}
		for attr := range pair.res {
			if _, ok := pair.ds.Schema.Attributes[attr]; !ok {
				t.Errorf("%s data source lacks attribute %q of the resource", name, attr)
			}
		}
	}

	// Core derives these from the path or rejects them on a policy.
	for _, name := range []string{"cost_object", "broker", "harness", "packages", "attached_to", "assignment_id"} {
		if _, ok := rs.Attributes[name]; ok {
			t.Errorf("%s must not be exposed on aidial_policy", name)
		}
	}
	if _, ok := as.Attributes["cost_object"]; !ok {
		t.Error("aidial_policy_assignment must expose the computed cost_object")
	}
	for _, d := range []string{rs.MarkdownDescription, as.MarkdownDescription, pds.Schema.MarkdownDescription, ads.Schema.MarkdownDescription} {
		if !strings.Contains(d, "preview") {
			t.Errorf("description must mention the preview API: %q", d)
		}
	}
}

func attrNames[A any](attributes map[string]A) map[string]struct{} {
	out := map[string]struct{}{}
	for name := range attributes {
		out[name] = struct{}{}
	}
	return out
}

func TestPolicyTypesRegistered(t *testing.T) {
	ctx := context.Background()
	resources := map[string]bool{}
	for _, f := range (&AidialProvider{}).Resources(ctx) {
		resp := &resource.MetadataResponse{}
		f().Metadata(ctx, resource.MetadataRequest{ProviderTypeName: "aidial"}, resp)
		resources[resp.TypeName] = true
	}
	sources := map[string]bool{}
	for _, f := range (&AidialProvider{}).DataSources(ctx) {
		resp := &datasource.MetadataResponse{}
		f().Metadata(ctx, datasource.MetadataRequest{ProviderTypeName: "aidial"}, resp)
		sources[resp.TypeName] = true
	}
	for _, name := range []string{"aidial_policy", "aidial_policy_assignment"} {
		if !resources[name] || !sources[name] {
			t.Errorf("%s must be registered as a resource and a data source", name)
		}
	}
	for _, name := range []string{"aidial_file_policy", "aidial_file_policy_assignment"} {
		if sources[name] {
			t.Errorf("%s must not exist: Core has no static-config policy endpoint", name)
		}
	}
}

func TestPolicyPathValidators(t *testing.T) {
	cases := []struct {
		name      string
		validator validator.String
		value     string
		ok        bool
	}{
		{"policy name", policyPathValidation(), "p", true},
		{"policy in folder", policyPathValidation(), "proj1/p", true},
		{"policy too deep", policyPathValidation(), "a/b/c", false},
		{"policy empty", policyPathValidation(), "", false},
		{"policy trailing slash", policyPathValidation(), "proj1/", false},
		{"policy leading slash", policyPathValidation(), "/p", false},
		{"assignment ok", policyAssignmentPathValidation(), "proj1/a1", true},
		{"assignment without folder", policyAssignmentPathValidation(), "a1", false},
		{"assignment too deep", policyAssignmentPathValidation(), "a/b/c", false},
		{"assignment empty part", policyAssignmentPathValidation(), "proj1//", false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			resp := &validator.StringResponse{}
			tc.validator.ValidateString(context.Background(), validator.StringRequest{Path: path.Root("path"), ConfigValue: types.StringValue(tc.value)}, resp)
			if resp.Diagnostics.HasError() == tc.ok {
				t.Fatalf("%q: got diagnostics %v, want ok=%v", tc.value, resp.Diagnostics, tc.ok)
			}
		})
	}
	// Unknown and null are the schema's business.
	for _, v := range []types.String{types.StringUnknown(), types.StringNull()} {
		resp := &validator.StringResponse{}
		policyPathValidation().ValidateString(context.Background(), validator.StringRequest{ConfigValue: v}, resp)
		if resp.Diagnostics.HasError() {
			t.Errorf("%v must not be validated: %v", v, resp.Diagnostics)
		}
	}
}

func TestRFC3339Validator(t *testing.T) {
	for value, ok := range map[string]bool{
		"2027-01-01T00:00:00Z":      true,
		"2027-01-01T00:00:00+02:00": true,
		"2027-01-01":                false,
		"2027-01-01T00:00:00":       false,
		"tomorrow":                  false,
	} {
		resp := &validator.StringResponse{}
		rfc3339Validator{}.ValidateString(context.Background(), validator.StringRequest{Path: path.Root("expires_at"), ConfigValue: types.StringValue(value)}, resp)
		if resp.Diagnostics.HasError() == ok {
			t.Errorf("%q: diagnostics %v, want ok=%v", value, resp.Diagnostics, ok)
		}
	}
}

func TestPolicyValidateConfig(t *testing.T) {
	r := &policyResource{}
	check := func(t *testing.T, model policyModel) []string {
		t.Helper()
		resp := &resource.ValidateConfigResponse{}
		r.ValidateConfig(context.Background(), resource.ValidateConfigRequest{Config: policyConfig(t, model)}, resp)
		var attrs []string
		for _, d := range resp.Diagnostics.Errors() {
			attrs = append(attrs, d.Summary())
		}
		return attrs
	}

	if got := check(t, capPlan(t, "p")); len(got) != 0 {
		t.Errorf("a valid cap must pass: %v", got)
	}
	if got := check(t, budgetPlan(t, "p")); len(got) != 0 {
		t.Errorf("a valid budget must pass: %v", got)
	}

	t.Run("budget without priority", func(t *testing.T) {
		m := budgetPlan(t, "p")
		m.Priority = types.Int64Null()
		if got := check(t, m); len(got) != 1 || got[0] != "Missing priority" {
			t.Errorf("got %v", got)
		}
	})
	t.Run("cap with priority", func(t *testing.T) {
		m := capPlan(t, "p")
		m.Priority = types.Int64Value(1)
		if got := check(t, m); len(got) != 1 || got[0] != "Unexpected priority" {
			t.Errorf("got %v", got)
		}
	})
	t.Run("unknown kind skips the priority check", func(t *testing.T) {
		m := capPlan(t, "p")
		m.Kind = types.StringUnknown()
		m.Priority = types.Int64Value(1)
		if got := check(t, m); len(got) != 0 {
			t.Errorf("got %v", got)
		}
	})
	t.Run("unknown priority skips the check", func(t *testing.T) {
		m := budgetPlan(t, "p")
		m.Priority = types.Int64Unknown()
		if got := check(t, m); len(got) != 0 {
			t.Errorf("got %v", got)
		}
	})
	t.Run("quantity is left to Core", func(t *testing.T) {
		m := capPlan(t, "p")
		m.Quantity = types.StringValue("requests")
		if got := check(t, m); len(got) != 0 {
			t.Errorf("got %v", got)
		}
	})
	for per, ok := range map[string]bool{
		"":                true,
		"subject":         true,
		"object":          true,
		"subject,object":  true,
		"object,subject":  false,
		"subject,subject": false,
	} {
		t.Run("per "+per, func(t *testing.T) {
			m := capPlan(t, "p")
			if per == "" {
				m.Per = strList(t)
			} else {
				m.Per = strList(t, strings.Split(per, ",")...)
			}
			if got := check(t, m); (len(got) == 0) != ok {
				t.Errorf("per %q: got %v, want ok=%v", per, got, ok)
			}
		})
	}
	t.Run("empty cost", func(t *testing.T) {
		m := capPlan(t, "p")
		m.Cost = cost(t, types.Float64Null(), types.Float64Null())
		if got := check(t, m); len(got) != 1 || got[0] != "Empty cost" {
			t.Errorf("got %v", got)
		}
	})
}

func TestPolicyCapRoundTrip(t *testing.T) {
	core := newFakePolicyCore()
	r := &policyResource{client: core.client(t)}

	plan := capPlan(t, "cap1") // object ["*"], per [], cost.day only
	resp, state := runPolicyCreate(t, r, plan)
	if resp.Diagnostics.HasError() {
		t.Fatalf("create: %v", resp.Diagnostics)
	}
	if core.requests[0] != "PUT /v1/policies/platform/cap1" || core.requests[1] != "GET /v1/policies/platform/cap1" {
		t.Fatalf("create must PUT and re-read with GET: %v", core.requests)
	}

	body := core.sent(t, "/v1/policies/platform/cap1")
	if body["object"] != "*" {
		t.Errorf(`object ["*"] must be sent as the string "*": %v`, body["object"])
	}
	if per, ok := body["per"].([]any); !ok || len(per) != 0 {
		t.Errorf("per [] must be sent as []: %v", body["per"])
	}
	for _, key := range []string{"id", "costObject", "priority", "displayName", "subject", "attachedTo"} {
		if _, ok := body[key]; ok {
			t.Errorf("%s must not be sent: %v", key, body)
		}
	}
	if c, _ := body["cost"].(map[string]any); c["day"] != float64(10) || len(c) != 1 {
		t.Errorf("cost must send only day: %v", body["cost"])
	}

	if state.ID.ValueString() != "platform/cap1" {
		t.Errorf("id = %v", state.ID)
	}
	if !state.Object.Equal(plan.Object) || !state.Per.Equal(plan.Per) || !state.Cost.Equal(plan.Cost) {
		t.Errorf("object/per/cost must read back as configured: %v / %v / %v", state.Object, state.Per, state.Cost)
	}
	if !state.Priority.IsNull() || !state.DisplayName.IsNull() || !state.Subject.IsNull() {
		t.Errorf("absent attributes must be null: %+v", state.policyBody)
	}

	_, again := runPolicyRead(t, r, state)
	if !again.Object.Equal(state.Object) || !again.Per.Equal(state.Per) || !again.Cost.Equal(state.Cost) || !again.Subject.Equal(state.Subject) {
		t.Errorf("read changed state: %+v vs %+v", again.policyBody, state.policyBody)
	}
}

func TestPolicyBudgetInFolderWithSubject(t *testing.T) {
	core := newFakePolicyCore()
	r := &policyResource{client: core.client(t)}

	plan := budgetPlan(t, "proj1/bud")
	plan.Per = strList(t, "subject", "object")
	plan.Object = strSet(t, "gpt-4o", "@pkg")
	plan.DisplayName = types.StringValue("Budget")
	rules, diags := types.ListValueFrom(context.Background(), policySubjectType, []ruleModel{
		{Function: types.StringValue("EQUAL"), Source: types.StringValue("roles"), Targets: strList(t, "b", "a")},
		{Function: types.StringValue("TRUE"), Source: types.StringNull(), Targets: types.ListNull(types.StringType)},
	})
	if diags.HasError() {
		t.Fatal(diags)
	}
	plan.Subject = rules

	resp, state := runPolicyCreate(t, r, plan)
	if resp.Diagnostics.HasError() {
		t.Fatalf("create: %v", resp.Diagnostics)
	}
	if core.requests[0] != "PUT /v1/policies/platform/proj1/bud" {
		t.Fatalf("the folder separator must be kept: %v", core.requests)
	}
	body := core.sent(t, "/v1/policies/platform/proj1/bud")
	if obj, _ := body["object"].([]any); len(obj) != 2 || obj[0] != "@pkg" {
		t.Errorf("object list must be sent as an array: %v", body["object"])
	}
	if body["priority"] != float64(2) || body["displayName"] != "Budget" {
		t.Errorf("priority/displayName not sent: %v", body)
	}
	if _, ok := body["id"]; ok {
		t.Errorf("id must not be sent: %v", body)
	}
	sent, _ := body["subject"].([]any)
	first, _ := sent[0].(map[string]any)
	if targets, _ := first["targets"].([]any); len(targets) != 2 || targets[0] != "b" {
		t.Errorf("targets order must be kept: %v", first)
	}
	if !state.Subject.Equal(plan.Subject) || !state.Object.Equal(plan.Object) {
		t.Errorf("subject/object did not read back unchanged: %v / %v", state.Subject, state.Object)
	}
	if state.ID.ValueString() != "platform/proj1/bud" {
		t.Errorf("id = %v", state.ID)
	}
}

func TestPolicyReadRemovesMissing(t *testing.T) {
	core := newFakePolicyCore()
	r := &policyResource{client: core.client(t)}
	prior := capPlan(t, "gone")
	prior.ID = types.StringValue("platform/gone")
	resp, _ := runPolicyRead(t, r, prior)
	if resp.Diagnostics.HasError() || !resp.State.Raw.IsNull() {
		t.Fatalf("a policy that is gone must leave state: %v", resp.Diagnostics)
	}
}

func TestPolicyDeleteReferencedKeepsCoreMessage(t *testing.T) {
	core := newFakePolicyCore()
	pr := &policyResource{client: core.client(t)}
	ar := &policyAssignmentResource{client: pr.client}

	plan := budgetPlan(t, "bud")
	if resp, _ := runPolicyCreate(t, pr, plan); resp.Diagnostics.HasError() {
		t.Fatalf("create: %v", resp.Diagnostics)
	}
	aplan := newAssignmentPlan("proj1/a1", "bud")
	if resp, _ := runAssignmentCreate(t, ar, aplan); resp.Diagnostics.HasError() {
		t.Fatalf("create assignment: %v", resp.Diagnostics)
	}

	state := policyState(t, plan)
	dresp := &resource.DeleteResponse{State: state}
	pr.Delete(context.Background(), resource.DeleteRequest{State: state}, dresp)
	if !dresp.Diagnostics.HasError() {
		t.Fatal("deleting a referenced policy must fail")
	}
	detail := dresp.Diagnostics.Errors()[0].Detail()
	if !strings.Contains(detail, "409") || !strings.Contains(detail, "referenced by 1 assignment") {
		t.Errorf("the error must carry Core's status and message: %q", detail)
	}
	if dresp.State.Raw.IsNull() {
		t.Error("a failed delete must keep the policy in state")
	}

	// After the assignment is gone, the delete goes through; a second one is a no-op.
	astate := assignmentState(t, aplan)
	adel := &resource.DeleteResponse{State: astate}
	ar.Delete(context.Background(), resource.DeleteRequest{State: astate}, adel)
	if adel.Diagnostics.HasError() {
		t.Fatalf("delete assignment: %v", adel.Diagnostics)
	}
	for i := 0; i < 2; i++ {
		d := &resource.DeleteResponse{State: state}
		pr.Delete(context.Background(), resource.DeleteRequest{State: state}, d)
		if d.Diagnostics.HasError() {
			t.Fatalf("delete %d: %v", i, d.Diagnostics)
		}
	}
}

func TestPolicyCoreRejectionReachesUser(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusUnprocessableEntity)
		_, _ = w.Write([]byte("a cap must have quantity 'cost', got 'requests'"))
	}))
	defer srv.Close()
	c, _ := client.NewClient(srv.URL, client.APIKeyCredentials("k"))
	plan := capPlan(t, "p")
	plan.Quantity = types.StringValue("requests")
	resp, _ := runPolicyCreate(t, &policyResource{client: c}, plan)
	if !resp.Diagnostics.HasError() || !strings.Contains(resp.Diagnostics.Errors()[0].Detail(), "a cap must have quantity 'cost'") {
		t.Fatalf("Core's 422 message must be shown: %v", resp.Diagnostics)
	}
}

func TestPolicyImportKeepsFolder(t *testing.T) {
	ctx := context.Background()
	r := &policyResource{}
	schema := policyResourceSchema().Schema
	for id, want := range map[string][2]string{
		"platform/p":       {"platform", "p"},
		"platform/proj1/p": {"platform", "proj1/p"},
	} {
		resp := &resource.ImportStateResponse{State: tfsdk.State{Schema: schema, Raw: tftypes.NewValue(schema.Type().TerraformType(ctx), nil)}}
		r.ImportState(ctx, resource.ImportStateRequest{ID: id}, resp)
		if resp.Diagnostics.HasError() {
			t.Fatalf("import %s: %v", id, resp.Diagnostics)
		}
		var bucket, p, gotID types.String
		resp.State.GetAttribute(ctx, path.Root("bucket"), &bucket)
		resp.State.GetAttribute(ctx, path.Root("path"), &p)
		resp.State.GetAttribute(ctx, path.Root("id"), &gotID)
		if bucket.ValueString() != want[0] || p.ValueString() != want[1] || gotID.ValueString() != id {
			t.Errorf("import %s: bucket=%v path=%v id=%v", id, bucket, p, gotID)
		}
	}
	for _, bad := range []string{"p", "/p", "platform/", ""} {
		resp := &resource.ImportStateResponse{State: tfsdk.State{Schema: schema, Raw: tftypes.NewValue(schema.Type().TerraformType(ctx), nil)}}
		r.ImportState(ctx, resource.ImportStateRequest{ID: bad}, resp)
		if !resp.Diagnostics.HasError() || !strings.Contains(resp.Diagnostics.Errors()[0].Detail(), "<bucket>/<path>") {
			t.Errorf("import %q must fail naming the format: %v", bad, resp.Diagnostics)
		}
	}
}

func TestPolicyDataSource(t *testing.T) {
	ctx := context.Background()
	core := newFakePolicyCore()
	c := core.client(t)
	if resp, _ := runPolicyCreate(t, &policyResource{client: c}, budgetPlan(t, "proj1/bud")); resp.Diagnostics.HasError() {
		t.Fatal(resp.Diagnostics)
	}

	d := &policyDataSource{client: c}
	var sresp datasource.SchemaResponse
	d.Schema(ctx, datasource.SchemaRequest{}, &sresp)
	read := func(p string) *datasource.ReadResponse {
		cfg := tfsdk.Config{Schema: sresp.Schema, Raw: tftypes.NewValue(sresp.Schema.Type().TerraformType(ctx), nil)}
		model := policyModel{
			ID: types.StringNull(), Bucket: types.StringValue("platform"), Path: types.StringValue(p),
			policyBody: policyBody{
				Per: types.ListNull(types.StringType), Object: types.SetNull(types.StringType), Cost: types.ObjectNull(policyCostAttrs),
				Subject: types.ListNull(policySubjectType),
			},
		}
		state := tfsdk.State{Schema: sresp.Schema, Raw: cfg.Raw}
		if diags := state.Set(ctx, &model); diags.HasError() {
			t.Fatal(diags)
		}
		resp := &datasource.ReadResponse{State: tfsdk.State{Schema: sresp.Schema, Raw: cfg.Raw}}
		d.Read(ctx, datasource.ReadRequest{Config: tfsdk.Config{Schema: sresp.Schema, Raw: state.Raw}}, resp)
		return resp
	}

	found := read("proj1/bud")
	if found.Diagnostics.HasError() {
		t.Fatalf("found: %v", found.Diagnostics)
	}
	var got policyModel
	if diags := found.State.Get(ctx, &got); diags.HasError() {
		t.Fatal(diags)
	}
	if got.ID.ValueString() != "platform/proj1/bud" || got.Kind.ValueString() != "budget" || got.Priority.ValueInt64() != 2 {
		t.Errorf("data source state = %+v", got)
	}

	missing := read("nope")
	if !missing.Diagnostics.HasError() {
		t.Fatal("a missing policy must be an error")
	}
	if detail := missing.Diagnostics.Errors()[0].Detail(); !strings.Contains(detail, "platform") || !strings.Contains(detail, "nope") {
		t.Errorf("the error must name bucket and path: %q", detail)
	}
}

func TestPolicyObjectMappingReadsBareString(t *testing.T) {
	api := &client.Policy{Object: client.PolicyObject{"*"}, Per: &[]string{}}
	body, diags := policyFromAPI(context.Background(), policyBody{}, api)
	if diags.HasError() {
		t.Fatal(diags)
	}
	if !body.Object.Equal(strSet(t, "*")) {
		t.Errorf("object = %v", body.Object)
	}
	if body.Per.IsNull() || len(body.Per.Elements()) != 0 {
		t.Errorf("per [] must stay an empty list: %v", body.Per)
	}
	empty, _ := policyFromAPI(context.Background(), policyBody{}, &client.Policy{})
	if !empty.Per.IsNull() || !empty.Object.IsNull() || !empty.Cost.IsNull() || !empty.Subject.IsNull() {
		t.Errorf("absent collections must be null: %+v", empty)
	}
}
