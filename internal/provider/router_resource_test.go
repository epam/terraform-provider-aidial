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
	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-go/tftypes"
)

// fakeRouterCore imitates the parts of DIAL Core 0.51.0 the router resource
// depends on, as observed against a real Core: camelCase bodies, and a GET that
// fills in forwardAuthToken false, maxRetryAttempts 1 and empty defaults,
// interceptors, dependencies and descriptionKeywords for whatever was not sent.
type fakeRouterCore struct {
	mu       sync.Mutex
	stored   []byte
	received []byte
	paths    []string
}

func (f *fakeRouterCore) client(t *testing.T) *client.Client {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		f.mu.Lock()
		defer f.mu.Unlock()
		f.paths = append(f.paths, r.Method+" "+r.URL.EscapedPath())
		switch r.Method {
		case http.MethodPut:
			f.stored, _ = io.ReadAll(r.Body)
			f.received = append([]byte(nil), f.stored...)
			_, _ = w.Write([]byte(`{"name":"r"}`))
		case http.MethodGet:
			if f.stored == nil {
				w.WriteHeader(http.StatusNotFound)
				return
			}
			var doc map[string]any
			_ = json.Unmarshal(f.stored, &doc)
			doc["name"] = "r"
			for key, value := range map[string]any{"forwardAuthToken": false, "maxRetryAttempts": 1, "defaults": map[string]any{}, "status": "valid",
				"responsesDefaults": map[string]any{}, "dependencies": []any{}, "descriptionKeywords": []any{}, "interceptors": []any{}} {
				if _, set := doc[key]; !set {
					doc[key] = value
				}
			}
			_ = json.NewEncoder(w).Encode(doc)
		case http.MethodDelete:
			if f.stored == nil {
				w.WriteHeader(http.StatusNotFound)
				return
			}
			f.stored = nil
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

func (f *fakeRouterCore) body(t *testing.T) map[string]any {
	t.Helper()
	var doc map[string]any
	if err := json.Unmarshal(f.received, &doc); err != nil {
		t.Fatalf("received body is not JSON: %v", err)
	}
	return doc
}

func routerResourceSchema(t *testing.T) resource.SchemaResponse {
	t.Helper()
	var resp resource.SchemaResponse
	(&routerResource{}).Schema(context.Background(), resource.SchemaRequest{}, &resp)
	return resp
}

// newRouterPlan is a plan with the identity set, computed attributes unknown
// and everything else null, as Terraform produces for a minimal configuration.
func newRouterPlan() routerModel {
	return routerModel{
		ID:      types.StringUnknown(),
		Bucket:  types.StringValue("platform"),
		Path:    types.StringValue("r"),
		Name:    types.StringUnknown(),
		APIName: types.StringUnknown(),
		routerBody: routerBody{
			Description: types.StringNull(), DisplayName: types.StringNull(),
			DisplayVersion: types.StringNull(), IconURL: types.StringNull(), CatalogSchemaID: types.StringNull(), EditorURL: types.StringNull(),
			ForwardAuthToken: types.BoolUnknown(), AnalyticsSecured: types.BoolUnknown(), MaxRetryAttempts: types.Int64Unknown(),
			UserRoles:      types.SetNull(types.StringType),
			DefaultHeaders: types.MapUnknown(types.StringType),
			Features:       types.ObjectNull(modelFeaturesAttrTypes),
			Interfaces:     types.MapNull(types.ObjectType{AttrTypes: modelInterfaceAttrTypes}),

			ApplicationTypeSchemaID: types.StringNull(), ApplicationProperties: types.DynamicNull(),
			ResourceDependencies: types.ListNull(types.ObjectType{AttrTypes: appResourceDependencyAttrTypes}),
			Mode:                 types.StringNull(), Decision: types.ObjectNull(routerDecisionAttrTypes),

			Defaults: types.DynamicNull(), CatalogProperties: types.DynamicNull(), ResponsesDefaults: types.DynamicNull(),

			Dependencies: types.SetUnknown(types.StringType), DescriptionKeywords: types.SetUnknown(types.StringType),
			Interceptors: types.SetUnknown(types.StringType), InputAttachmentTypes: types.SetNull(types.StringType),
			MaxInputAttachments: types.Int64Null(), Intro: types.StringNull(), Reference: types.StringNull(),
			OverrideName: types.StringNull(), BaseURL: types.StringNull(), ResponsesEndpoint: types.StringNull(),
		},
	}
}

func newRouterState(t *testing.T, plan routerModel) tfsdk.State {
	t.Helper()
	ctx := context.Background()
	schema := routerResourceSchema(t).Schema
	state := tfsdk.State{Schema: schema, Raw: tftypes.NewValue(schema.Type().TerraformType(ctx), nil)}
	if diags := state.Set(ctx, &plan); diags.HasError() {
		t.Fatalf("state: %v", diags)
	}
	return state
}

func runRouterCreate(t *testing.T, r *routerResource, plan routerModel) (*resource.CreateResponse, routerModel) {
	t.Helper()
	ctx := context.Background()
	schema := routerResourceSchema(t).Schema
	req := resource.CreateRequest{Plan: tfsdk.Plan{Schema: schema, Raw: tftypes.NewValue(schema.Type().TerraformType(ctx), nil)}}
	if diags := req.Plan.Set(ctx, &plan); diags.HasError() {
		t.Fatalf("plan: %v", diags)
	}
	resp := &resource.CreateResponse{State: tfsdk.State{Schema: schema, Raw: tftypes.NewValue(schema.Type().TerraformType(ctx), nil)}}
	r.Create(ctx, req, resp)
	var state routerModel
	if !resp.Diagnostics.HasError() {
		if diags := resp.State.Get(ctx, &state); diags.HasError() {
			t.Fatalf("state: %v", diags)
		}
	}
	return resp, state
}

func runRouterRead(t *testing.T, r *routerResource, prior routerModel) (*resource.ReadResponse, routerModel) {
	t.Helper()
	ctx := context.Background()
	state := newRouterState(t, prior)
	resp := &resource.ReadResponse{State: state}
	r.Read(ctx, resource.ReadRequest{State: state}, resp)
	var out routerModel
	if !resp.Diagnostics.HasError() && !resp.State.Raw.IsNull() {
		if diags := resp.State.Get(ctx, &out); diags.HasError() {
			t.Fatalf("state: %v", diags)
		}
	}
	return resp, out
}

func TestRouterSchemasAreValidAndMatchModels(t *testing.T) {
	ctx := context.Background()
	rs := routerResourceSchema(t).Schema
	if diags := rs.ValidateImplementation(ctx); diags.HasError() {
		t.Fatalf("resource schema: %v", diags)
	}
	if state := newRouterState(t, newRouterPlan()); state.Raw.IsNull() {
		t.Fatal("state is null")
	}

	var api, file datasource.SchemaResponse
	(&routerDataSource{}).Schema(ctx, datasource.SchemaRequest{}, &api)
	(&fileRouterDataSource{}).Schema(ctx, datasource.SchemaRequest{}, &file)
	for name, s := range map[string]datasource.SchemaResponse{"api": api, "file": file} {
		if diags := s.Schema.ValidateImplementation(ctx); diags.HasError() {
			t.Fatalf("%s data source schema: %v", name, diags)
		}
	}
	for name := range rs.Attributes {
		if name == "bucket" || name == "path" || name == "id" || name == "api_name" || name == "name" {
			continue
		}
		if _, ok := api.Schema.Attributes[name]; !ok {
			t.Errorf("aidial_router data source lacks attribute %q of the resource", name)
		}
		if _, ok := file.Schema.Attributes[name]; !ok {
			t.Errorf("aidial_file_router data source lacks attribute %q of the resource", name)
		}
	}
	// Core's Router has none of these; DIAL Core rejects an endpoint.
	for _, name := range []string{"endpoint", "mcp", "routes", "external_services", "allow_user_external_services", "viewer_url", "author", "created_at"} {
		if _, ok := rs.Attributes[name]; ok {
			t.Errorf("%s must not be exposed on aidial_router", name)
		}
	}
	for _, name := range []string{"mode", "decision", "application_type_schema_id", "application_properties", "resource_dependencies"} {
		if _, ok := rs.Attributes[name]; !ok {
			t.Errorf("aidial_router lacks %q", name)
		}
	}
	for _, d := range []string{rs.MarkdownDescription, api.Schema.MarkdownDescription, file.Schema.MarkdownDescription} {
		if !strings.Contains(d, "preview") {
			t.Errorf("description must mention the preview API: %q", d)
		}
	}
}

func TestRouterTypesRegistered(t *testing.T) {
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
	if !resources["aidial_router"] {
		t.Error("aidial_router resource is not registered")
	}
	for _, name := range []string{"aidial_router", "aidial_file_router"} {
		if !sources[name] {
			t.Errorf("%s data source is not registered", name)
		}
	}
}

func TestRouterMinimalCreateSendsOnlyConfiguredFields(t *testing.T) {
	core := &fakeRouterCore{}
	r := &routerResource{client: core.client(t)}

	resp, state := runRouterCreate(t, r, newRouterPlan())
	if resp.Diagnostics.HasError() {
		t.Fatalf("create: %v", resp.Diagnostics)
	}
	if body := core.body(t); len(body) != 0 {
		t.Fatalf("expected an empty request body (computed attributes are not sent), got %v", body)
	}
	if core.paths[0] != "PUT /v1/routers/platform/r" || core.paths[1] != "GET /v1/routers/platform/r" {
		t.Fatalf("create must PUT and re-read with GET, requests: %v", core.paths)
	}
	if state.ID.ValueString() != "platform/r" || state.APIName.ValueString() != "r" || state.Name.ValueString() != "r" {
		t.Errorf("id=%v api_name=%v name=%v", state.ID, state.APIName, state.Name)
	}
	if state.ForwardAuthToken.ValueBool() || state.MaxRetryAttempts.ValueInt64() != 1 {
		t.Errorf("Core defaults not read back: %v / %v", state.ForwardAuthToken, state.MaxRetryAttempts)
	}
	if !state.Mode.IsNull() || !state.Decision.IsNull() || !state.ApplicationTypeSchemaID.IsNull() || !state.ResourceDependencies.IsNull() {
		t.Errorf("attributes Core omits must be null: %+v", state.routerBody)
	}
}

func TestRouterDecisionRoundTrip(t *testing.T) {
	core := &fakeRouterCore{}
	r := &routerResource{client: core.client(t)}

	plan := newRouterPlan()
	plan.Mode = types.StringValue("decision")
	decision, diags := types.ObjectValueFrom(context.Background(), routerDecisionAttrTypes, routerDecisionModel{
		Body: types.BoolValue(true), MaxDecisions: types.Int64Value(3), TimeoutMs: types.Int64Null(),
	})
	if diags.HasError() {
		t.Fatal(diags)
	}
	plan.Decision = decision

	resp, state := runRouterCreate(t, r, plan)
	if resp.Diagnostics.HasError() {
		t.Fatalf("create: %v", resp.Diagnostics)
	}
	body := core.body(t)
	sent, _ := body["decision"].(map[string]any)
	if body["mode"] != "decision" || sent["body"] != true || sent["maxDecisions"] != float64(3) {
		t.Fatalf("mode/decision not sent in camelCase: %v", body)
	}
	if _, ok := sent["timeoutMs"]; ok {
		t.Errorf("unset timeout_ms must not be sent: %v", sent)
	}
	if !state.Decision.Equal(plan.Decision) || state.Mode.ValueString() != "decision" {
		t.Errorf("decision did not read back unchanged: %v / %v", state.Mode, state.Decision)
	}

	// A second read changes nothing: no drift.
	_, again := runRouterRead(t, r, state)
	if !again.Decision.Equal(state.Decision) || !again.Mode.Equal(state.Mode) || !again.Interfaces.Equal(state.Interfaces) {
		t.Errorf("read changed state: %+v vs %+v", again.routerBody, state.routerBody)
	}
}

func TestRouterDecisionWithProxyIsNotCrossChecked(t *testing.T) {
	core := &fakeRouterCore{}
	r := &routerResource{client: core.client(t)}
	plan := newRouterPlan()
	plan.Mode = types.StringValue("proxy")
	plan.Decision, _ = types.ObjectValueFrom(context.Background(), routerDecisionAttrTypes, routerDecisionModel{
		Body: types.BoolValue(false), MaxDecisions: types.Int64Null(), TimeoutMs: types.Int64Value(10),
	})
	if resp, _ := runRouterCreate(t, r, plan); resp.Diagnostics.HasError() {
		t.Fatalf("mode and decision must not be cross-checked: %v", resp.Diagnostics)
	}
	body := core.body(t)
	if body["mode"] != "proxy" || body["decision"] == nil {
		t.Fatalf("both must be sent as configured: %v", body)
	}
}

func TestRouterReadRemovesMissing(t *testing.T) {
	core := &fakeRouterCore{}
	r := &routerResource{client: core.client(t)}
	prior := newRouterPlan()
	prior.ID = types.StringValue("platform/r")
	prior.Name, prior.APIName = types.StringValue("r"), types.StringValue("r")
	resp, _ := runRouterRead(t, r, prior)
	if resp.Diagnostics.HasError() || !resp.State.Raw.IsNull() {
		t.Fatalf("a router that is gone must leave state: %v", resp.Diagnostics)
	}
}

func runStringValidators(t *testing.T, validators []validator.String, value string) bool {
	t.Helper()
	failed := false
	for _, v := range validators {
		resp := &validator.StringResponse{}
		v.ValidateString(context.Background(), validator.StringRequest{ConfigValue: types.StringValue(value)}, resp)
		failed = failed || resp.Diagnostics.HasError()
	}
	return failed
}

func TestRouterBucketPathAndModeValidation(t *testing.T) {
	rs := routerResourceSchema(t).Schema
	bucket := identityFromResourceSchema(t, "bucket", rs)
	if !bucket.required {
		t.Fatalf("bucket must be required: %+v", bucket)
	}
	for value, wantFail := range map[string]bool{"platform": false, "public": true, "": true} {
		if got := runStringValidators(t, bucket.validators, value); got != wantFail {
			t.Errorf("bucket %q: failed=%v, want %v", value, got, wantFail)
		}
	}
	path := identityFromResourceSchema(t, "path", rs)
	if runStringValidators(t, path.validators, "") != true || runStringValidators(t, path.validators, "r") != false {
		t.Error("path must be non-empty")
	}
	mode := identityFromResourceSchema(t, "mode", rs)
	for value, wantFail := range map[string]bool{"proxy": false, "decision": false, "other": true} {
		if got := runStringValidators(t, mode.validators, value); got != wantFail {
			t.Errorf("mode %q: failed=%v, want %v", value, got, wantFail)
		}
	}
}

func TestRouterSchemaAndPropertiesComeTogether(t *testing.T) {
	ctx := context.Background()
	schema := routerResourceSchema(t).Schema
	raw := func(schemaID, properties any) tfsdk.Config {
		holder := tfsdk.Plan{Schema: schema, Raw: tftypes.NewValue(schema.Type().TerraformType(ctx), nil)}
		plan := newRouterPlan()
		plan.ID, plan.Name, plan.APIName = types.StringNull(), types.StringNull(), types.StringNull()
		plan.ForwardAuthToken, plan.AnalyticsSecured, plan.MaxRetryAttempts = types.BoolNull(), types.BoolNull(), types.Int64Null()
		plan.DefaultHeaders = types.MapNull(types.StringType)
		plan.Dependencies, plan.DescriptionKeywords, plan.Interceptors = types.SetNull(types.StringType), types.SetNull(types.StringType), types.SetNull(types.StringType)
		if schemaID != nil {
			plan.ApplicationTypeSchemaID = types.StringValue("https://s/x")
		}
		if properties != nil {
			plan.ApplicationProperties = types.DynamicValue(types.ObjectValueMust(map[string]attr.Type{}, map[string]attr.Value{}))
		}
		if diags := holder.Set(ctx, &plan); diags.HasError() {
			t.Fatalf("config: %v", diags)
		}
		return tfsdk.Config{Schema: schema, Raw: holder.Raw}
	}
	for name, tc := range map[string]struct {
		schemaID, properties any
		wantErr              bool
	}{
		"neither":         {nil, nil, false},
		"both":            {1, 1, false},
		"schema only":     {1, nil, true},
		"properties only": {nil, 1, true},
	} {
		resp := &resource.ValidateConfigResponse{}
		(&routerResource{}).ValidateConfig(ctx, resource.ValidateConfigRequest{Config: raw(tc.schemaID, tc.properties)}, resp)
		if resp.Diagnostics.HasError() != tc.wantErr {
			t.Errorf("%s: error=%v, want %v (%v)", name, resp.Diagnostics.HasError(), tc.wantErr, resp.Diagnostics)
		}
	}
}

func TestRouterDataSourceFoundAndMissing(t *testing.T) {
	var gotPath string
	c := modelDataSourceServer(t, func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.EscapedPath()
		if strings.HasSuffix(gotPath, "/missing") {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		_, _ = w.Write([]byte(`{"name":"routers/platform/r","displayName":"R","mode":"decision",
			"decision":{"body":true,"maxDecisions":2,"timeoutMs":100},"interfaces":{"chat":{"base_url":"http://i"}}}`))
	})

	resp := readToolsetSource(t, &routerDataSource{client: c}, map[string]string{"bucket": "platform", "path": "r"})
	if resp.Diagnostics.HasError() {
		t.Fatalf("unexpected diagnostics: %v", resp.Diagnostics)
	}
	if gotPath != "/v1/routers/platform/r" {
		t.Fatalf("unexpected request path %q", gotPath)
	}
	var mode types.String
	var decision types.Object
	resp.State.GetAttribute(context.Background(), pathRoot("mode"), &mode)
	resp.State.GetAttribute(context.Background(), pathRoot("decision"), &decision)
	if mode.ValueString() != "decision" || decision.IsNull() {
		t.Errorf("mode/decision not populated: %v / %v", mode, decision)
	}

	resp = readToolsetSource(t, &routerDataSource{client: c}, map[string]string{"bucket": "platform", "path": "missing"})
	if !resp.Diagnostics.HasError() || !strings.Contains(resp.Diagnostics[0].Detail(), `"missing"`) {
		t.Fatalf("a missing router must be an error naming bucket and path: %v", resp.Diagnostics)
	}
}

func TestFileRouterDataSourceFoundAndMissing(t *testing.T) {
	var gotPath string
	c := modelDataSourceServer(t, func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.EscapedPath()
		if strings.HasSuffix(gotPath, "/missing") {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		_, _ = w.Write([]byte(`{"name":"static","mode":"proxy"}`))
	})
	resp := readToolsetSource(t, &fileRouterDataSource{client: c}, map[string]string{"name": "static"})
	if resp.Diagnostics.HasError() {
		t.Fatalf("unexpected diagnostics: %v", resp.Diagnostics)
	}
	if gotPath != "/v1/admin/config/file/routers/static" {
		t.Fatalf("unexpected request path %q", gotPath)
	}
	var mode types.String
	resp.State.GetAttribute(context.Background(), pathRoot("mode"), &mode)
	if mode.ValueString() != "proxy" {
		t.Errorf("mode = %v", mode)
	}
	resp = readToolsetSource(t, &fileRouterDataSource{client: c}, map[string]string{"name": "missing"})
	if !resp.Diagnostics.HasError() {
		t.Fatal("a missing file router must be an error")
	}
}
