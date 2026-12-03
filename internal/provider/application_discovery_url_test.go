package provider

import (
	"context"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-go/tftypes"
)

func authSettingsSchema(t *testing.T) schema.SingleNestedAttribute {
	t.Helper()
	services := applicationNestedResourceAttributes()["external_services"].(schema.MapNestedAttribute)
	return services.NestedObject.Attributes["auth_settings"].(schema.SingleNestedAttribute)
}

func TestDiscoveryURLValidator(t *testing.T) {
	cases := map[string]bool{
		"https://mcp.example.com/path": false,
		"http://host.docker.internal":  false,
		"not-a-url":                    true,
		"/relative/path":               true,
		"ftp://host":                   true,
		"https://":                     true,
		"":                             true,
	}
	attribute := authSettingsSchema(t).Attributes["discovery_url"].(schema.StringAttribute)
	for value, wantErr := range cases {
		resp := &validator.StringResponse{}
		for _, v := range attribute.Validators {
			v.ValidateString(context.Background(), validator.StringRequest{Path: path.Root("discovery_url"), ConfigValue: types.StringValue(value)}, resp)
		}
		if resp.Diagnostics.HasError() != wantErr {
			t.Errorf("discovery_url %q: error=%v, want %v", value, resp.Diagnostics.HasError(), wantErr)
		}
	}
	// Null and unknown values are not checked.
	for _, v := range []types.String{types.StringNull(), types.StringUnknown()} {
		resp := &validator.StringResponse{}
		discoveryURLValidator{}.ValidateString(context.Background(), validator.StringRequest{ConfigValue: v}, resp)
		if resp.Diagnostics.HasError() {
			t.Errorf("%v must not be validated", v)
		}
	}
}

// modifierObjectType is the shape the plan modifiers read: the attribute under
// test and its sibling authentication_type.
var modifierObjectType = tftypes.Object{AttributeTypes: map[string]tftypes.Type{
	"authentication_type": tftypes.String,
	"client_id":           tftypes.String,
	"discovery_url":       tftypes.String,
}}

func modifierSchema() schema.Schema {
	return schema.Schema{Attributes: map[string]schema.Attribute{
		"authentication_type": schema.StringAttribute{Optional: true},
		"client_id":           schema.StringAttribute{Optional: true, Computed: true},
		"discovery_url":       schema.StringAttribute{Optional: true},
	}}
}

func modifierValue(authType, clientID, discoveryURL any) tftypes.Value {
	return tftypes.NewValue(modifierObjectType, map[string]tftypes.Value{
		"authentication_type": tftypes.NewValue(tftypes.String, authType),
		"client_id":           tftypes.NewValue(tftypes.String, clientID),
		"discovery_url":       tftypes.NewValue(tftypes.String, discoveryURL),
	})
}

func runStringModifier(t *testing.T, m planmodifier.String, attribute string, state, plan tftypes.Value) *planmodifier.StringResponse {
	t.Helper()
	ctx := context.Background()
	s := modifierSchema()
	req := planmodifier.StringRequest{
		Path:  path.Root(attribute),
		State: tfsdk.State{Schema: s, Raw: state},
		Plan:  tfsdk.Plan{Schema: s, Raw: plan},
	}
	if !state.IsNull() {
		if diags := req.State.GetAttribute(ctx, req.Path, &req.StateValue); diags.HasError() {
			t.Fatalf("state value: %v", diags)
		}
	} else {
		req.StateValue = types.StringNull()
	}
	if diags := req.Plan.GetAttribute(ctx, req.Path, &req.PlanValue); diags.HasError() {
		t.Fatalf("plan value: %v", diags)
	}
	resp := &planmodifier.StringResponse{PlanValue: req.PlanValue}
	m.PlanModifyString(ctx, req, resp)
	if resp.Diagnostics.HasError() {
		t.Fatalf("modifier: %v", resp.Diagnostics)
	}
	return resp
}

func TestKeepRegisteredClientValue(t *testing.T) {
	unknown := tftypes.UnknownValue
	cases := []struct {
		name        string
		state, plan tftypes.Value
		want        types.String
	}{
		{"create has no state", tftypes.NewValue(modifierObjectType, nil), modifierValue("OAUTH", unknown, nil), types.StringUnknown()},
		{"unrelated update keeps registered value", modifierValue("OAUTH", "reg", "https://d"), modifierValue("OAUTH", unknown, "https://d"), types.StringValue("reg")},
		{"switch to API_KEY stays unknown", modifierValue("OAUTH", "reg", "https://d"), modifierValue("API_KEY", unknown, nil), types.StringUnknown()},
		{"switch to OAUTH stays unknown", modifierValue("API_KEY", nil, nil), modifierValue("OAUTH", unknown, "https://d"), types.StringUnknown()},
		{"new service (null state value) stays unknown", modifierValue("OAUTH", nil, "https://d"), modifierValue("OAUTH", unknown, "https://d"), types.StringUnknown()},
		{"configured value is not touched", modifierValue("OAUTH", "reg", nil), modifierValue("OAUTH", "mine", nil), types.StringValue("mine")},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			resp := runStringModifier(t, keepRegisteredClientValue{}, "client_id", c.state, c.plan)
			if !resp.PlanValue.Equal(c.want) {
				t.Errorf("plan value = %v, want %v", resp.PlanValue, c.want)
			}
		})
	}
}

func TestReplaceOnDiscoveryURLChange(t *testing.T) {
	cases := []struct {
		name        string
		state, plan tftypes.Value
		want        bool
	}{
		{"create", tftypes.NewValue(modifierObjectType, nil), modifierValue("OAUTH", nil, "https://a"), false},
		{"changed", modifierValue("OAUTH", "c", "https://a"), modifierValue("OAUTH", "c", "https://b"), true},
		{"unchanged", modifierValue("OAUTH", "c", "https://a"), modifierValue("OAUTH", "c", "https://a"), false},
		{"added", modifierValue("OAUTH", "c", nil), modifierValue("OAUTH", "c", "https://a"), false},
		{"removed with explicit fields", modifierValue("OAUTH", "c", "https://a"), modifierValue("OAUTH", "c", nil), false},
		{"new service", modifierValue("OAUTH", nil, nil), modifierValue("OAUTH", nil, "https://a"), false},
		{"unknown plan", modifierValue("OAUTH", "c", "https://a"), modifierValue("OAUTH", "c", tftypes.UnknownValue), false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			resp := runStringModifier(t, replaceOnDiscoveryURLChange{}, "discovery_url", c.state, c.plan)
			if resp.RequiresReplace != c.want {
				t.Errorf("RequiresReplace = %v, want %v", resp.RequiresReplace, c.want)
			}
		})
	}
}

func TestDiscoveryURLSchemaWiring(t *testing.T) {
	auth := authSettingsSchema(t)
	if d := auth.Attributes["discovery_url"].(schema.StringAttribute); d.Computed || !d.Optional {
		t.Error("discovery_url must be optional and not computed")
	}
	for _, name := range []string{"client_id", "authorization_endpoint", "token_endpoint"} {
		a := auth.Attributes[name].(schema.StringAttribute)
		if !a.Optional || !a.Computed || len(a.PlanModifiers) != 1 {
			t.Errorf("%s must be optional, computed and carry the registered-client modifier", name)
		}
	}
	if s := auth.Attributes["scopes_supported"].(schema.SetAttribute); s.Computed {
		t.Error("scopes_supported must not be computed")
	}
	if diags := applicationResourceSchema(t).Schema.ValidateImplementation(context.Background()); diags.HasError() {
		t.Fatalf("schema: %v", diags)
	}
}

// coreRegistersClient imitates Core registering an OAuth client for a service
// that has discovery_url and no client_id: it fills in the client fields, an
// empty scopes list and the server-set fields the provider ignores.
func coreRegistersClient(doc map[string]any) {
	coreFillsNestedDefaults(doc)
	services, _ := doc["external_services"].(map[string]any)
	for _, raw := range services {
		auth, _ := raw.(map[string]any)["auth_settings"].(map[string]any)
		if auth == nil || auth["discovery_url"] == nil {
			continue
		}
		if auth["client_id"] == nil {
			auth["client_id"] = "registered-id"
			auth["authorization_endpoint"] = "https://d.example/authorize"
			auth["token_endpoint"] = "https://d.example/token"
			auth["dynamically_registered"] = true
		}
		auth["resource"] = "https://d.example"
		auth["redirect_uri"] = "https://example.test/callback"
		auth["token_endpoint_auth_method"] = "client_secret_basic"
		if auth["scopes_supported"] == nil {
			auth["scopes_supported"] = []any{}
		}
	}
}

func discoveryOnlyService(clientID, authorization, token attr.Value, scopes types.Set) attr.Value {
	auth := types.ObjectValueMust(appAuthAttrTypes, map[string]attr.Value{
		"authentication_type":    types.StringValue("OAUTH"),
		"discovery_url":          types.StringValue("https://d.example"),
		"client_id":              clientID,
		"client_secret":          types.StringNull(),
		"authorization_endpoint": authorization,
		"token_endpoint":         token,
		"scopes_supported":       scopes,
		"api_key_header":         types.StringNull(),
		"code_verifier":          types.StringNull(),
	})
	return types.ObjectValueMust(appServiceAttrTypes, map[string]attr.Value{
		"display_name": types.StringValue("S"), "description": types.StringNull(), "auth_settings": auth,
	})
}

func authAttributes(t *testing.T, services types.Map) map[string]attr.Value {
	t.Helper()
	return services.Elements()["svc"].(types.Object).Attributes()["auth_settings"].(types.Object).Attributes()
}

func TestApplicationRegisteredClientCreateAndUpdate(t *testing.T) {
	core := &fakeApplicationCore{transform: coreRegistersClient}
	r := &applicationResource{client: core.client(t)}
	objType := types.ObjectType{AttrTypes: appServiceAttrTypes}
	nullScopes := types.SetNull(types.StringType)

	// Create: only discovery_url is configured, the client fields are unknown.
	plan := newApplicationPlan("http://e")
	plan.ExternalServices = types.MapValueMust(objType, map[string]attr.Value{
		"svc": discoveryOnlyService(types.StringUnknown(), types.StringUnknown(), types.StringUnknown(), nullScopes),
	})
	resp, state := runApplicationCreate(t, r, plan)
	if resp.Diagnostics.HasError() {
		t.Fatalf("create: %v", resp.Diagnostics)
	}
	sent := core.body(t)["external_services"].(map[string]any)["svc"].(map[string]any)["auth_settings"].(map[string]any)
	if sent["discovery_url"] != "https://d.example" {
		t.Errorf("discovery_url not sent: %v", sent)
	}
	for _, key := range []string{"client_id", "authorization_endpoint", "token_endpoint", "client_secret", "scopes_supported"} {
		if _, ok := sent[key]; ok {
			t.Errorf("unknown or unset %s must not be sent: %v", key, sent)
		}
	}
	auth := authAttributes(t, state.ExternalServices)
	if auth["client_id"].(types.String).ValueString() != "registered-id" ||
		auth["authorization_endpoint"].(types.String).ValueString() != "https://d.example/authorize" ||
		auth["token_endpoint"].(types.String).ValueString() != "https://d.example/token" ||
		auth["discovery_url"].(types.String).ValueString() != "https://d.example" {
		t.Errorf("registered client not in state: %v", auth)
	}
	if !auth["scopes_supported"].(types.Set).IsNull() || !auth["client_secret"].(types.String).IsNull() {
		t.Errorf("empty scopes must read as null and the secret stay null: %v", auth)
	}
	for _, ignored := range []string{"resource", "redirect_uri", "token_endpoint_auth_method", "dynamically_registered"} {
		if _, ok := auth[ignored]; ok {
			t.Errorf("server-set field %q must not be exposed", ignored)
		}
	}

	// A refresh shows no change.
	_, refreshed := runApplicationRead(t, r, state)
	if !refreshed.ExternalServices.Equal(state.ExternalServices) {
		t.Errorf("refresh changed state:\n got %v\nwant %v", refreshed.ExternalServices, state.ExternalServices)
	}

	// Update: the plan carries the registered values (plan modifier), so the PUT sends them.
	plan.ExternalServices = types.MapValueMust(objType, map[string]attr.Value{
		"svc": discoveryOnlyService(types.StringValue("registered-id"), types.StringValue("https://d.example/authorize"), types.StringValue("https://d.example/token"), nullScopes),
	})
	resp, updated := runApplicationCreate(t, r, plan)
	if resp.Diagnostics.HasError() {
		t.Fatalf("update: %v", resp.Diagnostics)
	}
	sent = core.body(t)["external_services"].(map[string]any)["svc"].(map[string]any)["auth_settings"].(map[string]any)
	if sent["client_id"] != "registered-id" || sent["authorization_endpoint"] != "https://d.example/authorize" || sent["token_endpoint"] != "https://d.example/token" {
		t.Errorf("update must send the registered values: %v", sent)
	}
	if !updated.ExternalServices.Equal(plan.ExternalServices) {
		t.Errorf("state must equal the plan after update:\n got %v\nwant %v", updated.ExternalServices, plan.ExternalServices)
	}
}

func TestApplicationConfiguredEmptyScopesStayEmpty(t *testing.T) {
	core := &fakeApplicationCore{transform: coreRegistersClient}
	r := &applicationResource{client: core.client(t)}
	objType := types.ObjectType{AttrTypes: appServiceAttrTypes}
	empty := types.SetValueMust(types.StringType, []attr.Value{})

	plan := newApplicationPlan("http://e")
	plan.ExternalServices = types.MapValueMust(objType, map[string]attr.Value{
		"svc": discoveryOnlyService(types.StringUnknown(), types.StringUnknown(), types.StringUnknown(), empty),
	})
	resp, state := runApplicationCreate(t, r, plan)
	if resp.Diagnostics.HasError() {
		t.Fatalf("create: %v", resp.Diagnostics)
	}
	scopes := authAttributes(t, state.ExternalServices)["scopes_supported"].(types.Set)
	if scopes.IsNull() || len(scopes.Elements()) != 0 {
		t.Errorf("configured scopes_supported = [] must stay empty, got %v", scopes)
	}
}

func TestApplicationExplicitClientFieldsWithDiscoveryURL(t *testing.T) {
	core := &fakeApplicationCore{transform: coreRegistersClient}
	r := &applicationResource{client: core.client(t)}
	objType := types.ObjectType{AttrTypes: appServiceAttrTypes}

	svc := discoveryOnlyService(types.StringValue("mine"), types.StringValue("https://a/auth"), types.StringValue("https://a/tok"), types.SetNull(types.StringType))
	plan := newApplicationPlan("http://e")
	plan.ExternalServices = types.MapValueMust(objType, map[string]attr.Value{"svc": svc})
	resp, state := runApplicationCreate(t, r, plan)
	if resp.Diagnostics.HasError() {
		t.Fatalf("create: %v", resp.Diagnostics)
	}
	if !state.ExternalServices.Equal(plan.ExternalServices) {
		t.Errorf("configured fields must be kept:\n got %v\nwant %v", state.ExternalServices, plan.ExternalServices)
	}
}
