package provider

import (
	"context"
	"net/http"
	"strings"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

// pluginAPIBody is a plugin as DIAL Core 0.51.10 returns it: GET adds name and status.
const pluginAPIBody = `{"pluginId":"forward","settings":{"deployment":"gpt","n":1},"name":"p","status":"valid"}`

func stringAttrOf(t *testing.T, resp *datasource.ReadResponse, name string) string {
	t.Helper()
	var got types.String
	resp.State.GetAttribute(context.Background(), pathRoot(name), &got)
	return got.ValueString()
}

func settingsAttrOf(t *testing.T, resp *datasource.ReadResponse) types.Dynamic {
	t.Helper()
	var got types.Dynamic
	resp.State.GetAttribute(context.Background(), pathRoot("settings"), &got)
	return got
}

// --- 4.1 aidial_plugin ----------------------------------------------------

func TestPluginDataSourcePopulatesState(t *testing.T) {
	var gotPath string
	c := modelDataSourceServer(t, func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.EscapedPath()
		_, _ = w.Write([]byte(pluginAPIBody))
	})

	resp := readToolsetSource(t, &pluginDataSource{client: c}, map[string]string{"bucket": "platform", "path": "p"})
	if resp.Diagnostics.HasError() {
		t.Fatalf("unexpected diagnostics: %v", resp.Diagnostics)
	}
	if gotPath != "/v1/plugins/platform/p" {
		t.Fatalf("unexpected request path %q", gotPath)
	}
	for name, want := range map[string]string{
		"id": "platform/p", "bucket": "platform", "path": "p", "plugin_id": "forward", "url": "dial-plugin://p",
	} {
		if got := stringAttrOf(t, resp, name); got != want {
			t.Errorf("%s = %q, want %q", name, got, want)
		}
	}
	if want := settingsFromJSON(t, `{"deployment":"gpt","n":1}`); !settingsAttrOf(t, resp).Equal(want) {
		t.Errorf("settings = %v, want %v", settingsAttrOf(t, resp), want)
	}
}

func TestPluginDataSourceEmptySettingsAreNull(t *testing.T) {
	c := modelDataSourceServer(t, func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"pluginId":"forward","settings":{},"name":"p","status":"valid"}`))
	})
	resp := readToolsetSource(t, &pluginDataSource{client: c}, map[string]string{"bucket": "platform", "path": "p"})
	if resp.Diagnostics.HasError() {
		t.Fatalf("unexpected diagnostics: %v", resp.Diagnostics)
	}
	if !settingsAttrOf(t, resp).IsNull() {
		t.Errorf("a plugin without settings must read as null, got %v", settingsAttrOf(t, resp))
	}
}

func TestPluginDataSourceShape(t *testing.T) {
	var resp datasource.SchemaResponse
	(&pluginDataSource{}).Schema(context.Background(), datasource.SchemaRequest{}, &resp)
	if diags := resp.Schema.ValidateImplementation(context.Background()); diags.HasError() {
		t.Fatalf("schema: %v", diags)
	}
	for _, name := range []string{"name", "type"} {
		if _, has := resp.Schema.Attributes[name]; has {
			t.Errorf("aidial_plugin must not have %q", name)
		}
	}
	for _, name := range []string{"plugin_id", "settings", "url", "id"} {
		a, ok := resp.Schema.Attributes[name]
		if !ok || !a.IsComputed() || a.IsRequired() || a.IsOptional() {
			t.Errorf("%s must be computed only", name)
		}
	}
}

func TestPluginDataSourceMissingAndErrors(t *testing.T) {
	missing := modelDataSourceServer(t, func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(http.StatusNotFound) })
	resp := readToolsetSource(t, &pluginDataSource{client: missing}, map[string]string{"bucket": "platform", "path": "nope"})
	if !resp.Diagnostics.HasError() || !strings.Contains(resp.Diagnostics.Errors()[0].Summary(), "not found") ||
		!strings.Contains(resp.Diagnostics.Errors()[0].Detail(), `"platform"`) || !strings.Contains(resp.Diagnostics.Errors()[0].Detail(), `"nope"`) {
		t.Fatalf("a missing plugin must be a not-found error naming bucket and path, got %v", resp.Diagnostics)
	}

	failing := modelDataSourceServer(t, func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
		_, _ = w.Write([]byte("boom"))
	})
	resp = readToolsetSource(t, &pluginDataSource{client: failing}, map[string]string{"bucket": "platform", "path": "x"})
	if !resp.Diagnostics.HasError() || !strings.Contains(resp.Diagnostics.Errors()[0].Detail(), "500") || !strings.Contains(resp.Diagnostics.Errors()[0].Detail(), "boom") {
		t.Fatalf("an API error must carry status and body, got %v", resp.Diagnostics)
	}
}

func TestPluginDataSourceIdentity(t *testing.T) {
	bucket, path := dataSourceIdentity(t, &pluginDataSource{})
	checkIdentity(t, bucket, path)
}

// --- 4.2 aidial_file_plugin -----------------------------------------------

func TestFilePluginDataSourcePopulatesState(t *testing.T) {
	var gotPath string
	c := modelDataSourceServer(t, func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.EscapedPath()
		_, _ = w.Write([]byte(pluginAPIBody))
	})

	resp := readToolsetSource(t, &filePluginDataSource{client: c}, map[string]string{"name": "static"})
	if resp.Diagnostics.HasError() {
		t.Fatalf("unexpected diagnostics: %v", resp.Diagnostics)
	}
	if gotPath != "/v1/admin/config/file/plugins/static" {
		t.Fatalf("unexpected request path %q", gotPath)
	}
	for name, want := range map[string]string{"name": "static", "plugin_id": "forward", "url": "dial-plugin://static"} {
		if got := stringAttrOf(t, resp, name); got != want {
			t.Errorf("%s = %q, want %q", name, got, want)
		}
	}
	if want := settingsFromJSON(t, `{"deployment":"gpt","n":1}`); !settingsAttrOf(t, resp).Equal(want) {
		t.Errorf("settings = %v, want %v", settingsAttrOf(t, resp), want)
	}
}

func TestFilePluginDataSourceEscapesName(t *testing.T) {
	var gotPath string
	c := modelDataSourceServer(t, func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.EscapedPath()
		_, _ = w.Write([]byte(pluginAPIBody))
	})
	readToolsetSource(t, &filePluginDataSource{client: c}, map[string]string{"name": "a/b"})
	if gotPath != "/v1/admin/config/file/plugins/a%2Fb" {
		t.Fatalf("name must be escaped as one segment, got %q", gotPath)
	}
}

func TestFilePluginDataSourceShape(t *testing.T) {
	var file, api datasource.SchemaResponse
	(&filePluginDataSource{}).Schema(context.Background(), datasource.SchemaRequest{}, &file)
	(&pluginDataSource{}).Schema(context.Background(), datasource.SchemaRequest{}, &api)
	if diags := file.Schema.ValidateImplementation(context.Background()); diags.HasError() {
		t.Fatalf("file data source schema: %v", diags)
	}
	for _, name := range []string{"id", "bucket", "path"} {
		if _, has := file.Schema.Attributes[name]; has {
			t.Errorf("aidial_file_plugin must not have %q", name)
		}
	}
	for name := range file.Schema.Attributes {
		if _, ok := api.Schema.Attributes[name]; !ok && name != "name" {
			t.Errorf("aidial_plugin lacks attribute %q present in aidial_file_plugin", name)
		}
	}
	name := dataSourceIdentityFromSchema(t, "name", file)
	if !name.required || validate(t, name.validators, "") || !validate(t, name.validators, "a") {
		t.Error("name must be required, non-empty")
	}
}

func TestFilePluginDataSourceMissing(t *testing.T) {
	missing := modelDataSourceServer(t, func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(http.StatusNotFound) })
	resp := readToolsetSource(t, &filePluginDataSource{client: missing}, map[string]string{"name": "nope"})
	if !resp.Diagnostics.HasError() || !strings.Contains(resp.Diagnostics.Errors()[0].Detail(), `"nope"`) {
		t.Fatalf("a missing plugin must be an error naming it, got %v", resp.Diagnostics)
	}
}

func TestPluginTypesRegistered(t *testing.T) {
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
	if !resources["aidial_plugin"] {
		t.Error("aidial_plugin resource is not registered")
	}
	for _, name := range []string{"aidial_plugin", "aidial_file_plugin"} {
		if !sources[name] {
			t.Errorf("%s data source is not registered", name)
		}
	}
}
