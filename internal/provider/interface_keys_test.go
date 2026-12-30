package provider

import (
	"context"
	"testing"

	"github.com/epam/terraform-provider-aidial/internal/client"
	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

var (
	builtinInterfaceKeys = []string{"openaiChatCompletions", "openaiEmbeddings", "openaiResponses", "anthropicMessages"}
	decisionKeys         = []string{"openaiDecisions", "geminiDecisions", "typesafeSystemOne"}
)

// interfacesSchemaOf returns the `interfaces` attribute of a resource schema.
func interfacesSchemaOf(t *testing.T, r resource.Resource) schema.MapNestedAttribute {
	t.Helper()
	resp := &resource.SchemaResponse{}
	r.Schema(context.Background(), resource.SchemaRequest{}, resp)
	attr, ok := resp.Schema.Attributes["interfaces"].(schema.MapNestedAttribute)
	if !ok {
		t.Fatalf("%T has no interfaces map attribute", r)
	}
	return attr
}

// interfaceEntry builds one `interfaces` entry that sets only the given mode.
func interfaceEntry(mode types.String) types.Object {
	return types.ObjectValueMust(modelInterfaceAttrTypes, map[string]attr.Value{
		"base_url":        types.StringNull(),
		"mode":            mode,
		"translator":      types.ObjectNull(interfaceTranslatorAttrTypes),
		"override_paths":  types.MapNull(types.StringType),
		"default_headers": types.MapNull(types.StringType),
	})
}

// keyDiagnosticsFree runs every map validator of the attribute on a map that
// holds one entry under key and reports whether none of them failed.
func keyDiagnosticsFree(ctx context.Context, a schema.MapNestedAttribute, key string, entry types.Object) bool {
	value := types.MapValueMust(types.ObjectType{AttrTypes: modelInterfaceAttrTypes}, map[string]attr.Value{key: entry})
	resp := &validator.MapResponse{}
	for _, v := range a.Validators {
		v.ValidateMap(ctx, validator.MapRequest{ConfigValue: value, Path: path.Root("interfaces")}, resp)
	}
	return !resp.Diagnostics.HasError()
}

func TestInterfaceKeysOnEverySharedResource(t *testing.T) {
	ctx := context.Background()
	resources := map[string]resource.Resource{
		"aidial_model":       &modelResource{},
		"aidial_toolset":     &toolsetResource{},
		"aidial_interceptor": &interceptorResource{},
		"aidial_application": &applicationResource{},
		"aidial_router":      &routerResource{},
	}
	for name, r := range resources {
		a := interfacesSchemaOf(t, r)
		for _, key := range append(append([]string{}, builtinInterfaceKeys...), decisionKeys...) {
			if !keyDiagnosticsFree(ctx, a, key, interfaceEntry(types.StringNull())) {
				t.Errorf("%s: key %q must be accepted", name, key)
			}
		}
		for _, key := range []string{"openaiDecision", "typesafe_system_one", "geminiDecisions ", "fooBar", ""} {
			if keyDiagnosticsFree(ctx, a, key, interfaceEntry(types.StringNull())) {
				t.Errorf("%s: key %q must be rejected", name, key)
			}
		}
	}
}

func TestDecisionKeyTranslatorModeIsLeftToCore(t *testing.T) {
	ctx := context.Background()
	a := interfacesSchemaOf(t, &modelResource{})
	// Core answers 422 "cannot be served by a translator"; the provider must send
	// the configuration and not repeat that rule at plan time.
	translator := translatorObject(types.StringValue("http://t"), types.StringNull(), types.StringValue("openaiChatCompletions"))
	entry := types.ObjectValueMust(modelInterfaceAttrTypes, map[string]attr.Value{
		"base_url":        types.StringNull(),
		"mode":            types.StringValue("translator"),
		"translator":      translator,
		"override_paths":  types.MapNull(types.StringType),
		"default_headers": types.MapNull(types.StringType),
	})
	for _, key := range decisionKeys {
		if !keyDiagnosticsFree(ctx, a, key, entry) {
			t.Errorf("%s with mode translator must pass plan-time validation", key)
		}
	}
}

func TestTranslatorInterfaceTypesStayBuiltIn(t *testing.T) {
	ctx := context.Background()

	check := func(label string, validators []validator.String) {
		t.Helper()
		run := func(value string) bool {
			resp := &validator.StringResponse{}
			for _, v := range validators {
				v.ValidateString(ctx, validator.StringRequest{ConfigValue: types.StringValue(value), Path: path.Root("x")}, resp)
			}
			return !resp.Diagnostics.HasError()
		}
		for _, key := range builtinInterfaceKeys {
			if !run(key) {
				t.Errorf("%s: %q must be accepted", label, key)
			}
		}
		for _, key := range decisionKeys {
			if run(key) {
				t.Errorf("%s: %q must be rejected, DIAL Core answers 400 for it", label, key)
			}
		}
	}

	nested := interfacesSchemaOf(t, &modelResource{}).NestedObject.Attributes["translator"].(schema.SingleNestedAttribute)
	for _, side := range []string{"in", "out"} {
		check("interfaces translator "+side, nested.Attributes[side].(schema.StringAttribute).Validators)
	}

	resp := &resource.SchemaResponse{}
	(&translatorResource{}).Schema(ctx, resource.SchemaRequest{}, resp)
	for _, side := range []string{"in", "out"} {
		check("aidial_translator "+side, resp.Schema.Attributes[side].(schema.StringAttribute).Validators)
	}
}

func TestDecisionInterfaceEntryRoundTrip(t *testing.T) {
	ctx := context.Background()
	entry := types.ObjectValueMust(modelInterfaceAttrTypes, map[string]attr.Value{
		"base_url":        types.StringValue("https://decisions.example"),
		"mode":            types.StringNull(),
		"translator":      types.ObjectNull(interfaceTranslatorAttrTypes),
		"override_paths":  types.MapValueMust(types.StringType, map[string]attr.Value{"/openai/v1/decisions": types.StringValue("/decide")}),
		"default_headers": types.MapValueMust(types.StringType, map[string]attr.Value{"X-Test": types.StringValue("1")}),
	})
	planned := types.MapValueMust(types.ObjectType{AttrTypes: modelInterfaceAttrTypes}, map[string]attr.Value{
		"openaiDecisions":   entry,
		"typesafeSystemOne": interfaceEntry(types.StringNull()),
	})

	sent, err := interfacesFromMap(ctx, planned)
	if err != nil {
		t.Fatal(err)
	}
	d, ok := sent["openaiDecisions"]
	if !ok || d.BaseURL == nil || *d.BaseURL != "https://decisions.example" ||
		d.OverridePaths["/openai/v1/decisions"] != "/decide" || d.DefaultHeaders["X-Test"] != "1" {
		t.Fatalf("decision entry sent as %+v", sent)
	}
	if _, ok := sent["typesafeSystemOne"]; !ok {
		t.Fatalf("typesafeSystemOne dropped: %+v", sent)
	}

	// Core returns what was stored; the state must equal the plan so a re-plan is empty.
	api := map[string]client.ModelInterface{
		"openaiDecisions":   sent["openaiDecisions"],
		"typesafeSystemOne": sent["typesafeSystemOne"],
	}
	state, err := interfacesToMap(ctx, planned, api)
	if err != nil {
		t.Fatal(err)
	}
	if !state.Equal(planned) {
		t.Fatalf("state differs from plan:\n state: %v\n  plan: %v", state, planned)
	}

	// Without a prior entry (data source, import) both keys are reported as stored.
	imported, err := interfacesToMap(ctx, types.MapNull(types.ObjectType{AttrTypes: modelInterfaceAttrTypes}), api)
	if err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{"openaiDecisions", "typesafeSystemOne"} {
		if _, ok := imported.Elements()[key]; !ok {
			t.Errorf("%s missing after import: %v", key, imported)
		}
	}
}
