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
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-go/tftypes"
)

// fakePackageCore imitates DIAL Core 0.51.0's package API as observed: GET adds
// name and status, order and duplicates are kept, and DELETE answers 409 while
// `referenced` is set.
type fakePackageCore struct {
	mu         sync.Mutex
	stored     []byte
	received   []byte
	referenced bool
}

func (f *fakePackageCore) client(t *testing.T) *client.Client {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		f.mu.Lock()
		defer f.mu.Unlock()
		switch r.Method {
		case http.MethodPut:
			f.stored, _ = io.ReadAll(r.Body)
			f.received = append([]byte(nil), f.stored...)
			_, _ = w.Write([]byte(`{"name":"p"}`))
		case http.MethodGet:
			if f.stored == nil {
				w.WriteHeader(http.StatusNotFound)
				return
			}
			var doc map[string]any
			_ = json.Unmarshal(f.stored, &doc)
			doc["name"], doc["status"] = "p", "valid"
			_ = json.NewEncoder(w).Encode(doc)
		case http.MethodDelete:
			switch {
			case f.stored == nil:
				w.WriteHeader(http.StatusNotFound)
			case f.referenced:
				w.WriteHeader(http.StatusConflict)
				_, _ = w.Write([]byte("Package 'p' is referenced by 1 policy(ies), for example [pol]"))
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

func packageSchema(t *testing.T) resource.SchemaResponse {
	t.Helper()
	var resp resource.SchemaResponse
	(&packageResource{}).Schema(context.Background(), resource.SchemaRequest{}, &resp)
	return resp
}

func newPackagePlan(t *testing.T, deployments ...string) packageModel {
	t.Helper()
	list, diags := types.ListValueFrom(context.Background(), types.StringType, deployments)
	if diags.HasError() {
		t.Fatal(diags)
	}
	return packageModel{
		ID:          types.StringUnknown(),
		Bucket:      types.StringValue("platform"),
		Path:        types.StringValue("p"),
		Deployments: list,
		Description: types.StringNull(),
		Reference:   types.StringUnknown(),
	}
}

func packageState(t *testing.T, model *packageModel) tfsdk.State {
	t.Helper()
	ctx := context.Background()
	s := packageSchema(t).Schema
	state := tfsdk.State{Schema: s, Raw: tftypes.NewValue(s.Type().TerraformType(ctx), nil)}
	if model != nil {
		if diags := state.Set(ctx, model); diags.HasError() {
			t.Fatalf("state: %v", diags)
		}
	}
	return state
}

func packagePlan(t *testing.T, model packageModel) tfsdk.Plan {
	t.Helper()
	ctx := context.Background()
	s := packageSchema(t).Schema
	p := tfsdk.Plan{Schema: s, Raw: tftypes.NewValue(s.Type().TerraformType(ctx), nil)}
	if diags := p.Set(ctx, &model); diags.HasError() {
		t.Fatalf("plan: %v", diags)
	}
	return p
}

func deploymentsOf(t *testing.T, m packageModel) []string {
	t.Helper()
	var out []string
	if diags := m.Deployments.ElementsAs(context.Background(), &out, false); diags.HasError() {
		t.Fatal(diags)
	}
	return out
}

func TestPackageSchemaIsValid(t *testing.T) {
	rs := packageSchema(t).Schema
	if diags := rs.ValidateImplementation(context.Background()); diags.HasError() {
		t.Fatalf("schema: %v", diags)
	}
	if _, ok := rs.Attributes["name"]; ok {
		t.Error("name must not be exposed")
	}
	if got := identityFromResourceSchema(t, "reference", rs); !got.computed || got.required || got.optional {
		t.Errorf("reference must be computed only: %+v", got)
	}
}

func TestPackageDeploymentsRejectsEmptyList(t *testing.T) {
	a := packageSchema(t).Schema.Attributes["deployments"]
	if !a.IsRequired() {
		t.Fatal("deployments must be required")
	}
	ctx := context.Background()
	check := func(values ...string) bool {
		list, _ := types.ListValueFrom(ctx, types.StringType, append([]string{}, values...))
		resp := &validator.ListResponse{}
		for _, v := range a.(schema.ListAttribute).Validators {
			v.ValidateList(ctx, validator.ListRequest{ConfigValue: list}, resp)
		}
		return !resp.Diagnostics.HasError()
	}
	if check() {
		t.Error("an empty list must be rejected")
	}
	if !check("a") {
		t.Error("one deployment must be accepted")
	}
}

func TestPackageCreateKeepsOrderAndSetsReference(t *testing.T) {
	core := &fakePackageCore{}
	r := &packageResource{client: core.client(t)}
	ctx := context.Background()

	resp := &resource.CreateResponse{State: packageState(t, nil)}
	r.Create(ctx, resource.CreateRequest{Plan: packagePlan(t, newPackagePlan(t, "zeta", "alpha"))}, resp)
	if resp.Diagnostics.HasError() {
		t.Fatalf("create: %v", resp.Diagnostics)
	}
	var state packageModel
	resp.Diagnostics.Append(resp.State.Get(ctx, &state)...)
	if got := strings.Join(deploymentsOf(t, state), ","); got != "zeta,alpha" {
		t.Errorf("deployments order lost: %s", got)
	}
	if state.ID.ValueString() != "platform/p" || state.Reference.ValueString() != "@p" {
		t.Errorf("id/reference wrong: %q %q", state.ID.ValueString(), state.Reference.ValueString())
	}
	if !state.Description.IsNull() {
		t.Errorf("absent description must stay null: %v", state.Description)
	}
	if string(core.received) != `{"deployments":["zeta","alpha"]}` {
		t.Errorf("body must hold deployments only: %s", core.received)
	}
}

func TestPackageUpdateSendsDescription(t *testing.T) {
	core := &fakePackageCore{}
	r := &packageResource{client: core.client(t)}
	plan := newPackagePlan(t, "a")
	plan.Description = types.StringValue("d")
	resp := &resource.UpdateResponse{State: packageState(t, nil)}
	r.Update(context.Background(), resource.UpdateRequest{Plan: packagePlan(t, plan)}, resp)
	if resp.Diagnostics.HasError() {
		t.Fatalf("update: %v", resp.Diagnostics)
	}
	if string(core.received) != `{"deployments":["a"],"description":"d"}` {
		t.Errorf("unexpected body: %s", core.received)
	}
}

func TestPackageReadRemovesMissing(t *testing.T) {
	r := &packageResource{client: (&fakePackageCore{}).client(t)}
	prior := newPackagePlan(t, "a")
	prior.ID, prior.Reference = types.StringValue("platform/p"), types.StringValue("@p")
	st := packageState(t, &prior)
	resp := &resource.ReadResponse{State: st}
	r.Read(context.Background(), resource.ReadRequest{State: st}, resp)
	if resp.Diagnostics.HasError() || !resp.State.Raw.IsNull() {
		t.Fatalf("404 must remove the resource: %v", resp.Diagnostics)
	}
}

func TestPackageDeleteSurfacesConflict(t *testing.T) {
	core := &fakePackageCore{stored: []byte(`{"deployments":["a"]}`), referenced: true}
	r := &packageResource{client: core.client(t)}
	prior := newPackagePlan(t, "a")
	prior.ID, prior.Reference = types.StringValue("platform/p"), types.StringValue("@p")
	resp := &resource.DeleteResponse{}
	r.Delete(context.Background(), resource.DeleteRequest{State: packageState(t, &prior)}, resp)
	if !resp.Diagnostics.HasError() || !strings.Contains(resp.Diagnostics[0].Detail(), "referenced by 1 policy") {
		t.Fatalf("409 body must reach the user: %v", resp.Diagnostics)
	}
	core.referenced = false
	resp = &resource.DeleteResponse{}
	r.Delete(context.Background(), resource.DeleteRequest{State: packageState(t, &prior)}, resp)
	if resp.Diagnostics.HasError() {
		t.Fatalf("delete: %v", resp.Diagnostics)
	}
}

func TestPackageImportState(t *testing.T) {
	r := &packageResource{}
	resp := &resource.ImportStateResponse{State: packageState(t, nil)}
	r.ImportState(context.Background(), resource.ImportStateRequest{ID: "platform/p"}, resp)
	if resp.Diagnostics.HasError() {
		t.Fatalf("import: %v", resp.Diagnostics)
	}
	bad := &resource.ImportStateResponse{State: packageState(t, nil)}
	r.ImportState(context.Background(), resource.ImportStateRequest{ID: "p"}, bad)
	if !bad.Diagnostics.HasError() {
		t.Error("an ID without a bucket must be rejected")
	}
}

func TestPackageDataSourceReadsAndReportsMissing(t *testing.T) {
	ctx := context.Background()
	core := &fakePackageCore{stored: []byte(`{"deployments":["b","a"],"description":"d"}`)}
	d := &packageDataSource{client: core.client(t)}

	var sch datasource.SchemaResponse
	d.Schema(ctx, datasource.SchemaRequest{}, &sch)
	if diags := sch.Schema.ValidateImplementation(ctx); diags.HasError() {
		t.Fatalf("schema: %v", diags)
	}
	cfg := packageModel{Bucket: types.StringValue("platform"), Path: types.StringValue("p"),
		ID: types.StringNull(), Deployments: types.ListNull(types.StringType), Description: types.StringNull(), Reference: types.StringNull()}
	run := func() *datasource.ReadResponse {
		config := tfsdk.Config{Schema: sch.Schema, Raw: tftypes.NewValue(sch.Schema.Type().TerraformType(ctx), nil)}
		state := tfsdk.State{Schema: sch.Schema, Raw: config.Raw}
		tmp := tfsdk.State{Schema: sch.Schema, Raw: config.Raw}
		tmp.Set(ctx, &cfg)
		config.Raw = tmp.Raw
		resp := &datasource.ReadResponse{State: state}
		d.Read(ctx, datasource.ReadRequest{Config: config}, resp)
		return resp
	}
	resp := run()
	if resp.Diagnostics.HasError() {
		t.Fatalf("read: %v", resp.Diagnostics)
	}
	var got packageModel
	resp.State.Get(ctx, &got)
	if strings.Join(deploymentsOf(t, got), ",") != "b,a" || got.Reference.ValueString() != "@p" || got.Description.ValueString() != "d" {
		t.Errorf("unexpected state: %+v", got)
	}

	core.stored = nil
	if resp := run(); !resp.Diagnostics.HasError() || !strings.Contains(resp.Diagnostics[0].Summary(), "not found") {
		t.Errorf("missing package must be an error: %v", resp.Diagnostics)
	}
}
