package provider

import (
	"context"
	"testing"

	"github.com/epam/terraform-provider-aidial/internal/client"
	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

func TestResourceDependenciesRoundTrip(t *testing.T) {
	ctx := context.Background()
	access, _ := types.SetValueFrom(ctx, types.StringType, []string{"READ"})
	obj, diags := types.ObjectValue(appResourceDependencyAttrTypes, map[string]attr.Value{
		"link_id":    types.StringValue("docs"),
		"kind":       types.StringUnknown(),
		"access":     access,
		"required":   types.BoolUnknown(),
		"delegate":   types.BoolNull(),
		"target_url": types.StringValue("files/{current-user}/"),
	})
	if diags.HasError() {
		t.Fatal(diags)
	}
	plan, diags := types.ListValue(types.ObjectType{AttrTypes: appResourceDependencyAttrTypes}, []attr.Value{obj})
	if diags.HasError() {
		t.Fatal(diags)
	}

	api, err := resourceDependenciesFromList(ctx, plan)
	if err != nil {
		t.Fatal(err)
	}
	if len(api) != 1 || *api[0].Kind != resourceLinkKind || api[0].Required != nil || api[0].Delegate != nil ||
		*api[0].Target.URL != "files/{current-user}/" || len(api[0].Access) != 1 {
		t.Fatalf("unexpected API value: %+v", api)
	}

	f := false
	api[0].Required, api[0].Delegate = &f, &f
	state, err := resourceDependenciesToList(ctx, plan, api)
	if err != nil {
		t.Fatal(err)
	}
	var models []appResourceDependencyModel
	if diags := state.ElementsAs(ctx, &models, false); diags.HasError() {
		t.Fatal(diags)
	}
	if len(models) != 1 || models[0].Required.IsNull() || models[0].Required.ValueBool() || models[0].TargetURL.ValueString() != "files/{current-user}/" {
		t.Fatalf("unexpected state: %+v", models)
	}
}

func TestResourceDependenciesEmpty(t *testing.T) {
	ctx := context.Background()
	elem := types.ObjectType{AttrTypes: appResourceDependencyAttrTypes}

	state, err := resourceDependenciesToList(ctx, types.ListNull(elem), nil)
	if err != nil || !state.IsNull() {
		t.Fatalf("no dependencies should read as null, got %v (%v)", state, err)
	}
	empty := types.ListValueMust(elem, []attr.Value{})
	state, err = resourceDependenciesToList(ctx, empty, nil)
	if err != nil || state.IsNull() || len(state.Elements()) != 0 {
		t.Fatalf("a configured empty list must be kept, got %v (%v)", state, err)
	}
	if got, _ := resourceDependenciesFromList(ctx, types.ListNull(elem)); got != nil {
		t.Fatalf("null list must send nothing, got %v", got)
	}
}

// Core 0.51.0 leaves required and delegate out of the stored dependency when
// they are false, so they must read back as false, not null.
func TestResourceDependenciesOmittedFlagsReadFalse(t *testing.T) {
	ctx := context.Background()
	id, url := "d", "files/public/d/"
	elem := types.ObjectType{AttrTypes: appResourceDependencyAttrTypes}
	state, err := resourceDependenciesToList(ctx, types.ListNull(elem), []client.ApplicationResourceDependency{
		{LinkID: &id, Access: []string{"READ"}, Target: &client.ResourceDependencyTarget{URL: &url}},
	})
	if err != nil {
		t.Fatal(err)
	}
	var models []appResourceDependencyModel
	if diags := state.ElementsAs(ctx, &models, false); diags.HasError() {
		t.Fatal(diags)
	}
	if models[0].Required.IsNull() || models[0].Required.ValueBool() || models[0].Delegate.IsNull() || models[0].Delegate.ValueBool() {
		t.Fatalf("omitted flags must read false: %+v", models[0])
	}
}
