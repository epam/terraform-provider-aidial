package provider

import (
	"context"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/epam/terraform-provider-aidial/internal/client"
)

func featuresWithEfforts(t *testing.T, efforts types.Set) types.Object {
	t.Helper()
	values := map[string]attr.Value{}
	for name, typ := range modelFeaturesAttrTypes {
		switch typ {
		case types.BoolType:
			values[name] = types.BoolNull()
		case types.StringType:
			values[name] = types.StringNull()
		}
	}
	values["reasoning_efforts"] = efforts
	obj, diags := types.ObjectValue(modelFeaturesAttrTypes, values)
	if diags.HasError() {
		t.Fatalf("build features: %v", diags)
	}
	return obj
}

func reasoningEfforts(t *testing.T, obj types.Object) types.Set {
	t.Helper()
	set, ok := obj.Attributes()["reasoning_efforts"].(types.Set)
	if !ok {
		t.Fatalf("reasoning_efforts is not a set: %v", obj)
	}
	return set
}

func TestFeaturesToObjectReasoningEfforts(t *testing.T) {
	ctx := context.Background()
	emptySet := types.SetValueMust(types.StringType, []attr.Value{})
	nonEmpty := types.SetValueMust(types.StringType, []attr.Value{types.StringValue("low")})
	apiNoEfforts := &client.ModelFeatures{}

	cases := []struct {
		name      string
		prior     types.Object
		api       *client.ModelFeatures
		wantNull  bool
		wantCount int
	}{
		{"prior empty, API omits: keep empty", featuresWithEfforts(t, emptySet), apiNoEfforts, false, 0},
		{"prior null, API omits: null", featuresWithEfforts(t, types.SetNull(types.StringType)), apiNoEfforts, true, 0},
		{"prior unknown, API omits: null", featuresWithEfforts(t, types.SetUnknown(types.StringType)), apiNoEfforts, true, 0},
		{"prior non-empty, API omits: null (drift)", featuresWithEfforts(t, nonEmpty), apiNoEfforts, true, 0},
		{"no prior object, API omits: null", types.ObjectNull(modelFeaturesAttrTypes), apiNoEfforts, true, 0},
		{"prior empty, API returns values: API wins", featuresWithEfforts(t, emptySet), &client.ModelFeatures{ReasoningEfforts: []string{"low", "high"}}, false, 2},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			obj, err := featuresToObject(ctx, tc.prior, tc.api)
			if err != nil {
				t.Fatalf("featuresToObject: %v", err)
			}
			set := reasoningEfforts(t, obj)
			if set.IsNull() != tc.wantNull {
				t.Fatalf("null=%v, want %v (%v)", set.IsNull(), tc.wantNull, set)
			}
			if !set.IsNull() && len(set.Elements()) != tc.wantCount {
				t.Fatalf("got %d elements, want %d", len(set.Elements()), tc.wantCount)
			}
		})
	}
}

func TestSetStateKeepsEmptyReasoningEfforts(t *testing.T) {
	ctx := context.Background()
	prior := featuresWithEfforts(t, types.SetValueMust(types.StringType, []attr.Value{}))

	t.Run("model", func(t *testing.T) {
		state := modelResourceModel{Name: types.StringValue("m"), Features: prior}
		if err := setModelState(ctx, &state, &client.Model{Name: "m", Type: "CHAT", Features: &client.ModelFeatures{}}); err != nil {
			t.Fatal(err)
		}
		if s := reasoningEfforts(t, state.Features); s.IsNull() {
			t.Fatal("model: reasoning_efforts became null")
		}
	})
	t.Run("toolset", func(t *testing.T) {
		state := toolsetBody{Features: prior}
		if err := setToolsetBodyState(ctx, &state, &client.ToolSet{Features: &client.ModelFeatures{}}, false); err != nil {
			t.Fatal(err)
		}
		if s := reasoningEfforts(t, state.Features); s.IsNull() {
			t.Fatal("toolset: reasoning_efforts became null")
		}
	})
	t.Run("interceptor", func(t *testing.T) {
		state := interceptorBody{Features: prior}
		if err := setInterceptorBodyState(ctx, &state, &client.Interceptor{Features: &client.ModelFeatures{}}); err != nil {
			t.Fatal(err)
		}
		if s := reasoningEfforts(t, state.Features); s.IsNull() {
			t.Fatal("interceptor: reasoning_efforts became null")
		}
	})
	t.Run("application", func(t *testing.T) {
		state := applicationBody{Features: prior}
		if err := setApplicationBodyState(ctx, &state, &client.Application{Features: &client.ModelFeatures{}}); err != nil {
			t.Fatal(err)
		}
		if s := reasoningEfforts(t, state.Features); s.IsNull() {
			t.Fatal("application: reasoning_efforts became null")
		}
	})
}
