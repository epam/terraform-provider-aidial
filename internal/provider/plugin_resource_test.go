package provider

import (
	"bytes"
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
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-go/tftypes"
)

// fakePluginCore imitates DIAL Core 0.51.10's plugin API as observed: GET adds
// name and status and returns `settings` as `{}` when none were stored. The
// failure switches reproduce Core's 422 for an unknown plugin id.
type fakePluginCore struct {
	mu           sync.Mutex
	stored       []byte
	received     []byte
	puts         int
	paths        []string
	putStatus    int
	putBody      string
	deleteStatus int
	dropAfterPut bool
}

func (f *fakePluginCore) client(t *testing.T) *client.Client {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		f.mu.Lock()
		defer f.mu.Unlock()
		f.paths = append(f.paths, r.Method+" "+r.URL.EscapedPath())
		switch r.Method {
		case http.MethodPut:
			f.puts++
			if f.putStatus != 0 {
				w.WriteHeader(f.putStatus)
				_, _ = w.Write([]byte(f.putBody))
				return
			}
			f.stored, _ = io.ReadAll(r.Body)
			f.received = append([]byte(nil), f.stored...)
			if f.dropAfterPut {
				f.stored = nil
			}
			_, _ = w.Write([]byte(`{"name":"p"}`))
		case http.MethodGet:
			if f.stored == nil {
				w.WriteHeader(http.StatusNotFound)
				return
			}
			var doc map[string]any
			_ = json.Unmarshal(f.stored, &doc)
			if _, ok := doc["settings"]; !ok {
				doc["settings"] = map[string]any{}
			}
			doc["name"], doc["status"] = "p", "valid"
			_ = json.NewEncoder(w).Encode(doc)
		case http.MethodDelete:
			switch {
			case f.deleteStatus != 0:
				w.WriteHeader(f.deleteStatus)
				_, _ = w.Write([]byte("Forbidden"))
			case f.stored == nil:
				w.WriteHeader(http.StatusNotFound)
			default:
				f.stored = nil
				w.WriteHeader(http.StatusNoContent)
			}
		}
	}))
	t.Cleanup(srv.Close)
	c, err := client.NewClient(srv.URL, client.APIKeyCredentials("k"))
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func pluginSchema(t *testing.T) resource.SchemaResponse {
	t.Helper()
	var resp resource.SchemaResponse
	(&pluginResource{}).Schema(context.Background(), resource.SchemaRequest{}, &resp)
	return resp
}

// settingsFromJSON builds the dynamic value Terraform would hold for a configured
// object, with numbers as numbers and lists as tuples.
func settingsFromJSON(t *testing.T, raw string) types.Dynamic {
	t.Helper()
	decoder := json.NewDecoder(strings.NewReader(raw))
	decoder.UseNumber()
	var v any
	if err := decoder.Decode(&v); err != nil {
		t.Fatal(err)
	}
	return types.DynamicValue(jsonToAttrValue(v))
}

func newPluginPlan(pluginID string, settings types.Dynamic) pluginModel {
	return pluginModel{
		ID:       types.StringUnknown(),
		Bucket:   types.StringValue("platform"),
		Path:     types.StringValue("p"),
		PluginID: types.StringValue(pluginID),
		Settings: settings,
		URL:      types.StringUnknown(),
	}
}

func pluginStateOf(t *testing.T, model *pluginModel) tfsdk.State {
	t.Helper()
	ctx := context.Background()
	s := pluginSchema(t).Schema
	state := tfsdk.State{Schema: s, Raw: tftypes.NewValue(s.Type().TerraformType(ctx), nil)}
	if model != nil {
		if diags := state.Set(ctx, model); diags.HasError() {
			t.Fatalf("state: %v", diags)
		}
	}
	return state
}

func pluginPlanOf(t *testing.T, model pluginModel) tfsdk.Plan {
	t.Helper()
	ctx := context.Background()
	s := pluginSchema(t).Schema
	p := tfsdk.Plan{Schema: s, Raw: tftypes.NewValue(s.Type().TerraformType(ctx), nil)}
	if diags := p.Set(ctx, &model); diags.HasError() {
		t.Fatalf("plan: %v", diags)
	}
	return p
}

// pluginPrior is the state of a plugin that already exists on the fake Core.
func pluginPrior(pluginID string, settings types.Dynamic) pluginModel {
	m := newPluginPlan(pluginID, settings)
	m.ID, m.URL = types.StringValue("platform/p"), types.StringValue("dial-plugin://p")
	return m
}

func createPlugin(t *testing.T, core *fakePluginCore, plan pluginModel) (*resource.CreateResponse, pluginModel) {
	t.Helper()
	ctx := context.Background()
	r := &pluginResource{client: core.client(t)}
	resp := &resource.CreateResponse{State: pluginStateOf(t, nil)}
	r.Create(ctx, resource.CreateRequest{Plan: pluginPlanOf(t, plan)}, resp)
	var state pluginModel
	if !resp.Diagnostics.HasError() {
		resp.Diagnostics.Append(resp.State.Get(ctx, &state)...)
	}
	return resp, state
}

// --- 3.1 schema -----------------------------------------------------------

func TestPluginSchemaIsValid(t *testing.T) {
	rs := pluginSchema(t).Schema
	if diags := rs.ValidateImplementation(context.Background()); diags.HasError() {
		t.Fatalf("schema: %v", diags)
	}
	for _, name := range []string{"name", "type", "reference"} {
		if _, ok := rs.Attributes[name]; ok {
			t.Errorf("%s must not be exposed", name)
		}
	}
	if got := identityFromResourceSchema(t, "plugin_id", rs); !got.required || got.optional || got.computed {
		t.Errorf("plugin_id must be required only: %+v", got)
	}
	if got := identityFromResourceSchema(t, "url", rs); !got.computed || got.required || got.optional {
		t.Errorf("url must be computed only: %+v", got)
	}
	settings, ok := rs.Attributes["settings"].(schema.DynamicAttribute)
	if !ok || !settings.Optional || settings.Computed || settings.Required {
		t.Errorf("settings must be an optional, not computed, dynamic attribute: %+v", rs.Attributes["settings"])
	}
}

func TestPluginRejectsEmptyPluginIDAndPath(t *testing.T) {
	rs := pluginSchema(t).Schema
	for _, name := range []string{"plugin_id", "path"} {
		a := identityFromResourceSchema(t, name, rs)
		if validate(t, a.validators, "") {
			t.Errorf("an empty %s must be rejected", name)
		}
		if !validate(t, a.validators, "forward") {
			t.Errorf("a non-empty %s must be accepted", name)
		}
	}
}

func TestPluginDescriptionStatesPreviewAndNoPluginCode(t *testing.T) {
	description := pluginSchema(t).Schema.MarkdownDescription
	for _, want := range []string{"Preview", "ships no plugin code", "does not repeat those checks", "delete a plugin that a deployment still names"} {
		if !strings.Contains(description, want) {
			t.Errorf("description must mention %q", want)
		}
	}
}

// --- 3.2 state consistency ------------------------------------------------

func TestPluginUnsetSettingsAreOmittedAndStayNull(t *testing.T) {
	plan := newPluginPlan("forward", types.DynamicNull())
	body, err := pluginToAPI(plan)
	if err != nil {
		t.Fatal(err)
	}
	if body.Settings != nil {
		t.Fatalf("unset settings must not be sent: %s", body.Settings)
	}
	state := plan
	if err := setPluginState(&state, &client.Plugin{PluginID: "forward", Settings: json.RawMessage(`{}`)}); err != nil {
		t.Fatal(err)
	}
	if !state.Settings.IsNull() {
		t.Fatalf("Core's {} must read back as null when settings were not configured: %v", state.Settings)
	}
}

func TestPluginEmptySettingsAreSentAndStayEmpty(t *testing.T) {
	empty := types.DynamicValue(types.ObjectValueMust(map[string]attr.Type{}, map[string]attr.Value{}))
	plan := newPluginPlan("forward", empty)
	body, err := pluginToAPI(plan)
	if err != nil {
		t.Fatal(err)
	}
	if string(body.Settings) != `{}` {
		t.Fatalf("a configured {} must be sent, got %q", body.Settings)
	}
	state := plan
	if err := setPluginState(&state, &client.Plugin{PluginID: "forward", Settings: json.RawMessage(`{}`)}); err != nil {
		t.Fatal(err)
	}
	if state.Settings.IsNull() || !state.Settings.Equal(empty) {
		t.Fatalf("a configured {} must stay {}: %v", state.Settings)
	}
}

func TestPluginNestedSettingsKeepConfiguredValue(t *testing.T) {
	configured := settingsFromJSON(t, `{"deployment":"gpt","n":1,"ratio":0.5,"on":true,"nested":{"a":[1,"x",{"k":null}]}}`)
	plan := newPluginPlan("forward", configured)
	body, err := pluginToAPI(plan)
	if err != nil {
		t.Fatal(err)
	}
	// Core returns the same document with the keys in another order.
	returned := `{"on":true,"nested":{"a":[1,"x",{"k":null}]},"ratio":0.5,"n":1,"deployment":"gpt"}`
	if !bytes.Contains(body.Settings, []byte(`"deployment":"gpt"`)) {
		t.Fatalf("settings not sent as configured: %s", body.Settings)
	}
	state := plan
	if err := setPluginState(&state, &client.Plugin{PluginID: "forward", Settings: json.RawMessage(returned)}); err != nil {
		t.Fatal(err)
	}
	if !state.Settings.Equal(configured) {
		t.Fatalf("equal JSON must keep the configured value, so a re-plan is empty:\n got %v\nwant %v", state.Settings, configured)
	}
}

// A configuration can build settings with a typed list (tolist(...)), which the
// JSON read-back would turn into a tuple. The configured value must survive, or
// every plan after apply would show a change.
func TestPluginReadBackKeepsConfiguredTypes(t *testing.T) {
	configured := types.DynamicValue(types.ObjectValueMust(
		map[string]attr.Type{"names": types.ListType{ElemType: types.StringType}, "deployment": types.StringType},
		map[string]attr.Value{
			"names":      types.ListValueMust(types.StringType, []attr.Value{types.StringValue("a"), types.StringValue("b")}),
			"deployment": types.StringValue("gpt"),
		}))
	state := newPluginPlan("forward", configured)
	if err := setPluginState(&state, &client.Plugin{PluginID: "forward", Settings: json.RawMessage(`{"deployment":"gpt","names":["a","b"]}`)}); err != nil {
		t.Fatal(err)
	}
	if !state.Settings.Equal(configured) {
		t.Fatalf("the configured value must be kept when Core returns equal JSON:\n got %v\nwant %v", state.Settings, configured)
	}
}

func TestPluginStoredSettingsThatDifferShowAsAChange(t *testing.T) {
	configured := settingsFromJSON(t, `{"deployment":"gpt"}`)
	state := newPluginPlan("forward", configured)
	if err := setPluginState(&state, &client.Plugin{PluginID: "forward", Settings: json.RawMessage(`{"deployment":"changed"}`)}); err != nil {
		t.Fatal(err)
	}
	if state.Settings.Equal(configured) {
		t.Fatal("settings changed outside Terraform must differ from the configuration")
	}
	if !state.Settings.Equal(settingsFromJSON(t, `{"deployment":"changed"}`)) {
		t.Fatalf("state must hold Core's value: %v", state.Settings)
	}
}

func TestPluginNonObjectSettingsFailBeforeAnyRequest(t *testing.T) {
	core := &fakePluginCore{}
	list := types.DynamicValue(types.TupleValueMust([]attr.Type{types.StringType}, []attr.Value{types.StringValue("x")}))
	resp, _ := createPlugin(t, core, newPluginPlan("forward", list))
	if !resp.Diagnostics.HasError() || !strings.Contains(resp.Diagnostics[0].Detail(), "settings must be an object") {
		t.Fatalf("a list must be rejected as not an object: %v", resp.Diagnostics)
	}
	if core.puts != 0 {
		t.Fatalf("no request may be sent, got %d PUTs", core.puts)
	}
}

// --- 3.3 create -----------------------------------------------------------

func TestPluginCreateSendsBodyAndStoresReadBack(t *testing.T) {
	core := &fakePluginCore{}
	plan := newPluginPlan("forward", settingsFromJSON(t, `{"deployment":"gpt"}`))
	resp, state := createPlugin(t, core, plan)
	if resp.Diagnostics.HasError() {
		t.Fatalf("create: %v", resp.Diagnostics)
	}
	if string(core.received) != `{"pluginId":"forward","settings":{"deployment":"gpt"}}` {
		t.Errorf("body must hold pluginId and settings only: %s", core.received)
	}
	if state.ID.ValueString() != "platform/p" || state.URL.ValueString() != "dial-plugin://p" || state.PluginID.ValueString() != "forward" {
		t.Errorf("state wrong: id=%q url=%q plugin_id=%q", state.ID.ValueString(), state.URL.ValueString(), state.PluginID.ValueString())
	}
	if want := []string{"PUT /v1/plugins/platform/p", "GET /v1/plugins/platform/p"}; strings.Join(core.paths, ";") != strings.Join(want, ";") {
		t.Errorf("create must PUT then GET: %v", core.paths)
	}
}

func TestPluginCreateWithoutSettingsKeepsThemNull(t *testing.T) {
	core := &fakePluginCore{}
	resp, state := createPlugin(t, core, newPluginPlan("forward", types.DynamicNull()))
	if resp.Diagnostics.HasError() {
		t.Fatalf("create: %v", resp.Diagnostics)
	}
	if string(core.received) != `{"pluginId":"forward"}` || !state.Settings.IsNull() {
		t.Errorf("unset settings must be omitted and stay null: body %s, state %v", core.received, state.Settings)
	}
}

func TestPluginCreateSurfacesCoreValidationError(t *testing.T) {
	core := &fakePluginCore{
		putStatus: http.StatusUnprocessableEntity,
		putBody:   `{"validationWarnings":[{"field":"pluginId","message":"Plugin 'p': No plugin provider of id 'nope' is loaded"}]}`,
	}
	resp, _ := createPlugin(t, core, newPluginPlan("nope", types.DynamicNull()))
	if !resp.Diagnostics.HasError() {
		t.Fatal("a 422 must fail the create")
	}
	detail := resp.Diagnostics[0].Detail()
	if !strings.Contains(detail, "422") || !strings.Contains(detail, "No plugin provider of id 'nope' is loaded") {
		t.Errorf("Core's status and message must reach the user: %s", detail)
	}
	if !resp.State.Raw.IsNull() {
		t.Error("nothing may be stored after a failed create")
	}
}

func TestPluginCreateReportsPluginMissingAfterPut(t *testing.T) {
	resp, _ := createPlugin(t, &fakePluginCore{dropAfterPut: true}, newPluginPlan("forward", types.DynamicNull()))
	if !resp.Diagnostics.HasError() || !strings.Contains(resp.Diagnostics[0].Detail(), "not found after create") {
		t.Fatalf("a plugin that cannot be read after the PUT must be reported: %v", resp.Diagnostics)
	}
}

// --- 3.4 read -------------------------------------------------------------

func TestPluginReadRefreshesChangedValues(t *testing.T) {
	core := &fakePluginCore{stored: []byte(`{"pluginId":"other","settings":{"deployment":"changed"}}`)}
	r := &pluginResource{client: core.client(t)}
	prior := pluginPrior("forward", settingsFromJSON(t, `{"deployment":"gpt"}`))
	st := pluginStateOf(t, &prior)
	resp := &resource.ReadResponse{State: st}
	r.Read(context.Background(), resource.ReadRequest{State: st}, resp)
	if resp.Diagnostics.HasError() {
		t.Fatalf("read: %v", resp.Diagnostics)
	}
	var got pluginModel
	resp.State.Get(context.Background(), &got)
	if got.PluginID.ValueString() != "other" || !got.Settings.Equal(settingsFromJSON(t, `{"deployment":"changed"}`)) {
		t.Errorf("state must follow Core: %+v", got)
	}
}

func TestPluginReadKeepsEqualSettingsAndNullWhenNoneWereSet(t *testing.T) {
	core := &fakePluginCore{stored: []byte(`{"pluginId":"forward"}`)}
	r := &pluginResource{client: core.client(t)}
	prior := pluginPrior("forward", types.DynamicNull())
	st := pluginStateOf(t, &prior)
	resp := &resource.ReadResponse{State: st}
	r.Read(context.Background(), resource.ReadRequest{State: st}, resp)
	var got pluginModel
	resp.State.Get(context.Background(), &got)
	if resp.Diagnostics.HasError() || !got.Settings.IsNull() {
		t.Fatalf("Core's {} must not turn null settings into a change: %v %v", resp.Diagnostics, got.Settings)
	}
}

func TestPluginReadRemovesMissing(t *testing.T) {
	r := &pluginResource{client: (&fakePluginCore{}).client(t)}
	prior := pluginPrior("forward", types.DynamicNull())
	st := pluginStateOf(t, &prior)
	resp := &resource.ReadResponse{State: st}
	r.Read(context.Background(), resource.ReadRequest{State: st}, resp)
	if resp.Diagnostics.HasError() || !resp.State.Raw.IsNull() {
		t.Fatalf("404 must remove the resource (drift): %v", resp.Diagnostics)
	}
}

// --- 3.5 update -----------------------------------------------------------

func TestPluginUpdateSendsNewValuesAndStoresReadBack(t *testing.T) {
	core := &fakePluginCore{stored: []byte(`{"pluginId":"forward","settings":{"deployment":"gpt"}}`)}
	r := &pluginResource{client: core.client(t)}
	plan := pluginPrior("router", settingsFromJSON(t, `{"deployment":"claude","retries":2}`))
	resp := &resource.UpdateResponse{State: pluginStateOf(t, nil)}
	r.Update(context.Background(), resource.UpdateRequest{Plan: pluginPlanOf(t, plan)}, resp)
	if resp.Diagnostics.HasError() {
		t.Fatalf("update: %v", resp.Diagnostics)
	}
	if string(core.received) != `{"pluginId":"router","settings":{"deployment":"claude","retries":2}}` {
		t.Errorf("unexpected body: %s", core.received)
	}
	var got pluginModel
	resp.State.Get(context.Background(), &got)
	if got.PluginID.ValueString() != "router" || got.URL.ValueString() != "dial-plugin://p" {
		t.Errorf("state wrong: %+v", got)
	}
}

func TestPluginUpdateSurfacesCoreValidationError(t *testing.T) {
	core := &fakePluginCore{
		putStatus: http.StatusUnprocessableEntity,
		putBody:   `{"validationWarnings":[{"field":"settings.deployment","message":"deployment must be a name"}]}`,
	}
	r := &pluginResource{client: core.client(t)}
	resp := &resource.UpdateResponse{State: pluginStateOf(t, nil)}
	r.Update(context.Background(), resource.UpdateRequest{Plan: pluginPlanOf(t, pluginPrior("forward", types.DynamicNull()))}, resp)
	if !resp.Diagnostics.HasError() || !strings.Contains(resp.Diagnostics[0].Detail(), "deployment must be a name") {
		t.Fatalf("Core's 422 must reach the user: %v", resp.Diagnostics)
	}
}

// --- 3.6 delete -----------------------------------------------------------

func TestPluginDeleteCallsPathAndTreats404AsSuccess(t *testing.T) {
	core := &fakePluginCore{stored: []byte(`{"pluginId":"forward"}`)}
	r := &pluginResource{client: core.client(t)}
	prior := pluginPrior("forward", types.DynamicNull())
	resp := &resource.DeleteResponse{}
	r.Delete(context.Background(), resource.DeleteRequest{State: pluginStateOf(t, &prior)}, resp)
	if resp.Diagnostics.HasError() || core.stored != nil {
		t.Fatalf("delete: %v (stored %s)", resp.Diagnostics, core.stored)
	}
	if got := core.paths[len(core.paths)-1]; got != "DELETE /v1/plugins/platform/p" {
		t.Errorf("unexpected call: %s", got)
	}
	// Already gone: still success.
	resp = &resource.DeleteResponse{}
	r.Delete(context.Background(), resource.DeleteRequest{State: pluginStateOf(t, &prior)}, resp)
	if resp.Diagnostics.HasError() {
		t.Fatalf("a 404 on delete must be success: %v", resp.Diagnostics)
	}
}

func TestPluginDeleteSurfacesOtherErrors(t *testing.T) {
	core := &fakePluginCore{stored: []byte(`{"pluginId":"forward"}`), deleteStatus: http.StatusForbidden}
	r := &pluginResource{client: core.client(t)}
	prior := pluginPrior("forward", types.DynamicNull())
	resp := &resource.DeleteResponse{}
	r.Delete(context.Background(), resource.DeleteRequest{State: pluginStateOf(t, &prior)}, resp)
	if !resp.Diagnostics.HasError() || !strings.Contains(resp.Diagnostics[0].Detail(), "403") {
		t.Fatalf("a 403 must be reported: %v", resp.Diagnostics)
	}
}

// --- 3.7 import -----------------------------------------------------------

func TestPluginImportState(t *testing.T) {
	r := &pluginResource{}
	ctx := context.Background()

	resp := &resource.ImportStateResponse{State: pluginStateOf(t, nil)}
	r.ImportState(ctx, resource.ImportStateRequest{ID: "platform/p"}, resp)
	if resp.Diagnostics.HasError() {
		t.Fatalf("import: %v", resp.Diagnostics)
	}
	var got pluginModel
	resp.State.Get(ctx, &got)
	if got.ID.ValueString() != "platform/p" || got.Bucket.ValueString() != "platform" || got.Path.ValueString() != "p" {
		t.Errorf("id, bucket and path must be set: %+v", got)
	}

	for _, id := range []string{"p", "", "platform/", "/p"} {
		bad := &resource.ImportStateResponse{State: pluginStateOf(t, nil)}
		r.ImportState(ctx, resource.ImportStateRequest{ID: id}, bad)
		if !bad.Diagnostics.HasError() || !strings.Contains(bad.Diagnostics[0].Detail(), "<bucket>/<path>") {
			t.Errorf("import ID %q must be rejected with the usage message: %v", id, bad.Diagnostics)
		}
	}

	// Like the other resources, import does not check the bucket: Core answers 404
	// for any other one, so the import then fails as a non-existent object.
	other := &resource.ImportStateResponse{State: pluginStateOf(t, nil)}
	r.ImportState(ctx, resource.ImportStateRequest{ID: "public/p"}, other)
	if other.Diagnostics.HasError() {
		t.Errorf("the bucket is not checked at import: %v", other.Diagnostics)
	}
	missing := &resource.ReadResponse{State: other.State}
	(&pluginResource{client: (&fakePluginCore{}).client(t)}).Read(ctx, resource.ReadRequest{State: other.State}, missing)
	if !missing.State.Raw.IsNull() {
		t.Error("a plugin Core does not have must not stay in state after the first read")
	}
}
