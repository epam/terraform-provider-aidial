package provider

import (
	"context"
	"testing"

	"github.com/epam/terraform-provider-aidial/internal/client"
	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

func translatorObject(baseURL, in, out types.String) types.Object {
	return types.ObjectValueMust(interfaceTranslatorAttrTypes, map[string]attr.Value{
		"base_url": baseURL, "in": in, "out": out,
	})
}

func interfacesWith(mode types.String, translator types.Object) types.Map {
	return types.MapValueMust(types.ObjectType{AttrTypes: modelInterfaceAttrTypes}, map[string]attr.Value{
		"anthropicMessages": types.ObjectValueMust(modelInterfaceAttrTypes, map[string]attr.Value{
			"base_url":        types.StringNull(),
			"mode":            mode,
			"translator":      translator,
			"override_paths":  types.MapNull(types.StringType),
			"default_headers": types.MapNull(types.StringType),
		}),
	})
}

func TestInterfaceTranslatorIsSentFlat(t *testing.T) {
	ctx := context.Background()
	m := interfacesWith(types.StringValue("translator"),
		translatorObject(types.StringValue("http://t"), types.StringNull(), types.StringValue("openaiResponses")))
	got, err := interfacesFromMap(ctx, m)
	if err != nil {
		t.Fatal(err)
	}
	tr := got["anthropicMessages"].Translator
	if tr == nil || *tr.BaseURL != "http://t" || *tr.Out != "openaiResponses" || tr.In != nil {
		t.Fatalf("translator = %+v", tr)
	}
}

func TestInterfaceTranslatorStateMirrorsConfiguredFields(t *testing.T) {
	ctx := context.Background()
	in := "anthropicMessages"
	api := map[string]client.ModelInterface{"anthropicMessages": {
		Mode:       strPtr("translator"),
		Translator: &client.InterfaceTranslator{BaseURL: strPtr("http://t"), In: &in, Out: strPtr("openaiResponses")},
	}}

	// `in` was not configured: it must stay null even though Core returns it.
	prior := interfacesWith(types.StringValue("translator"),
		translatorObject(types.StringValue("http://t"), types.StringNull(), types.StringValue("openaiResponses")))
	state, err := interfacesToMap(ctx, prior, api)
	if err != nil {
		t.Fatal(err)
	}
	attrs := state.Elements()["anthropicMessages"].(types.Object).Attributes()["translator"].(types.Object).Attributes()
	if !attrs["in"].IsNull() || attrs["out"].(types.String).ValueString() != "openaiResponses" {
		t.Fatalf("translator state = %v", attrs)
	}

	// No prior entry (data source, import): Core's answer is reported as is.
	state, err = interfacesToMap(ctx, types.MapNull(types.ObjectType{AttrTypes: modelInterfaceAttrTypes}), api)
	if err != nil {
		t.Fatal(err)
	}
	attrs = state.Elements()["anthropicMessages"].(types.Object).Attributes()["translator"].(types.Object).Attributes()
	if attrs["in"].(types.String).ValueString() != "anthropicMessages" {
		t.Fatalf("translator state = %v", attrs)
	}
}

func TestInterfaceTranslatorValidator(t *testing.T) {
	ctx := context.Background()
	full := translatorObject(types.StringValue("http://t"), types.StringNull(), types.StringValue("openaiResponses"))
	noOut := translatorObject(types.StringValue("http://t"), types.StringNull(), types.StringNull())
	null := types.ObjectNull(interfaceTranslatorAttrTypes)

	cases := []struct {
		name       string
		mode       types.String
		translator types.Object
		ok         bool
	}{
		{"translator mode with translator", types.StringValue("translator"), full, true},
		{"passthrough without translator", types.StringValue("passthrough"), null, true},
		{"mode unset without translator", types.StringNull(), null, true},
		{"translator mode without translator", types.StringValue("translator"), null, false},
		{"translator mode missing out", types.StringValue("translator"), noOut, false},
		{"translator with passthrough", types.StringValue("passthrough"), full, false},
		{"translator with mode unset", types.StringNull(), full, false},
		{"unknown mode is skipped", types.StringUnknown(), null, true},
		{"unknown out is skipped", types.StringValue("translator"),
			translatorObject(types.StringValue("http://t"), types.StringNull(), types.StringUnknown()), true},
	}
	for _, c := range cases {
		resp := &validator.MapResponse{}
		interfaceTranslatorValidator{}.ValidateMap(ctx, validator.MapRequest{
			ConfigValue: interfacesWith(c.mode, c.translator), Path: path.Root("interfaces"),
		}, resp)
		if got := !resp.Diagnostics.HasError(); got != c.ok {
			t.Errorf("%s: valid = %v, want %v", c.name, got, c.ok)
		}
	}
}

func strPtr(s string) *string { return &s }
