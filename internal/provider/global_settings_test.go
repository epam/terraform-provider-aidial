package provider

import (
	"context"
	"testing"

	"github.com/epam/terraform-provider-aidial/internal/client"
	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

func nullGlobalSettingsBody() globalSettingsBody {
	return globalSettingsBody{
		GlobalInterceptors:  types.ListNull(types.StringType),
		RetriableErrorCodes: types.SetNull(types.Int64Type),
		RateLimitSchedule:   types.ObjectNull(rateLimitAttrs),
		SpendingLimits:      types.ObjectNull(spendingAttrs),
		Analytics:           types.ObjectNull(analyticsAttrs),
	}
}

func fullGlobalSettingsAPI() *client.GlobalSettings {
	s := func(v string) *string { return &v }
	b := true
	return &client.GlobalSettings{
		GlobalInterceptors:  &[]string{"i2", "i1"},
		RetriableErrorCodes: &[]int64{502, 503},
		RateLimitSchedule:   &client.RateLimitSchedule{ResetTime: s("00:00"), Timezone: s("UTC"), WeekStartDay: s("Mon")},
		SpendingLimits:      &client.SpendingLimits{DefaultCostObject: s("c"), Mode: s("enforce"), AutoBudgetSelection: &b, BudgetMandatory: &b},
		Analytics: &client.GlobalAnalyticsConfig{SecuredSubject: &[]client.GlobalSettingsRule{
			{Function: s("EQUAL"), Source: s("s"), Targets: &[]string{"x", "y"}},
			{Function: s("TRUE")},
		}},
	}
}

func TestGlobalSettingsRoundTrip(t *testing.T) {
	ctx := context.Background()
	api := fullGlobalSettingsAPI()

	state, diags := globalSettingsFromAPI(ctx, nullGlobalSettingsBody(), api)
	if diags.HasError() {
		t.Fatalf("fromAPI: %v", diags)
	}
	back, diags := globalSettingsToAPI(ctx, state)
	if diags.HasError() {
		t.Fatalf("toAPI: %v", diags)
	}

	if got := *back.GlobalInterceptors; len(got) != 2 || got[0] != "i2" {
		t.Fatalf("interceptor order lost: %v", got)
	}
	if len(*back.RetriableErrorCodes) != 2 || *back.RateLimitSchedule.WeekStartDay != "Mon" ||
		*back.SpendingLimits.Mode != "enforce" || !*back.SpendingLimits.BudgetMandatory {
		t.Fatalf("scalars lost: %+v", back)
	}
	rules := *back.Analytics.SecuredSubject
	if len(rules) != 2 || *rules[0].Function != "EQUAL" || len(*rules[0].Targets) != 2 || rules[1].Targets != nil {
		t.Fatalf("rules lost or a nil targets turned into []: %+v", rules)
	}
}

func TestGlobalSettingsOmittedFieldsAreNull(t *testing.T) {
	state, diags := globalSettingsFromAPI(context.Background(), nullGlobalSettingsBody(), &client.GlobalSettings{})
	if diags.HasError() {
		t.Fatal(diags)
	}
	if !state.GlobalInterceptors.IsNull() || !state.RetriableErrorCodes.IsNull() || !state.RateLimitSchedule.IsNull() ||
		!state.SpendingLimits.IsNull() || !state.Analytics.IsNull() {
		t.Fatalf("omitted fields must be null: %+v", state)
	}
}

// DIAL Core defaults everything it is not sent, so only rule targets can be
// omitted; a configured empty targets list must survive that.
func TestGlobalSettingsKeepsConfiguredEmptyTargets(t *testing.T) {
	ctx := context.Background()
	empty, _ := types.ListValue(types.StringType, nil)
	rule, _ := types.ObjectValueFrom(ctx, ruleAttrs, ruleModel{Function: types.StringValue("TRUE"), Source: types.StringValue("s"), Targets: empty})
	rules, _ := types.ListValue(securedSubjType.ElemType, []attr.Value{rule})
	prior := nullGlobalSettingsBody()
	prior.Analytics, _ = types.ObjectValueFrom(ctx, analyticsAttrs, analyticsModel{SecuredSubject: rules})

	function, source := "TRUE", "s"
	api := &client.GlobalSettings{Analytics: &client.GlobalAnalyticsConfig{SecuredSubject: &[]client.GlobalSettingsRule{{Function: &function, Source: &source}}}}
	state, diags := globalSettingsFromAPI(ctx, prior, api)
	if diags.HasError() {
		t.Fatal(diags)
	}
	if !state.Analytics.Equal(prior.Analytics) {
		t.Fatalf("configured empty targets were turned into null: %v", state.Analytics)
	}

	// With a null prior, omitted targets stay null.
	state, _ = globalSettingsFromAPI(ctx, nullGlobalSettingsBody(), api)
	if state.Analytics.Equal(prior.Analytics) {
		t.Fatal("omitted targets must be null when none were configured")
	}

	// An empty API list is an empty list.
	state, _ = globalSettingsFromAPI(ctx, nullGlobalSettingsBody(), &client.GlobalSettings{GlobalInterceptors: &[]string{}})
	if state.GlobalInterceptors.IsNull() || len(state.GlobalInterceptors.Elements()) != 0 {
		t.Fatalf("an empty API list must be an empty list: %+v", state.GlobalInterceptors)
	}
}

func TestGlobalSettingsSchemaDefaultsAreComputed(t *testing.T) {
	var rs resource.SchemaResponse
	(&globalSettingsResource{}).Schema(context.Background(), resource.SchemaRequest{}, &rs)
	for _, name := range []string{"global_interceptors", "retriable_error_codes", "rate_limit_schedule", "spending_limits", "analytics"} {
		a := rs.Schema.Attributes[name]
		if !a.IsOptional() || !a.IsComputed() {
			t.Errorf("%s must be optional and computed: DIAL Core fills in a default", name)
		}
	}
}

func TestGlobalSettingsToAPISendsEmptyList(t *testing.T) {
	body := nullGlobalSettingsBody()
	body.GlobalInterceptors, _ = types.ListValue(types.StringType, nil)
	api, diags := globalSettingsToAPI(context.Background(), body)
	if diags.HasError() {
		t.Fatal(diags)
	}
	if api.GlobalInterceptors == nil || len(*api.GlobalInterceptors) != 0 || api.RetriableErrorCodes != nil {
		t.Fatalf("expected [] for the configured list and nil for the rest: %+v", api)
	}
}

func TestGlobalSettingsSchemasAreValid(t *testing.T) {
	ctx := context.Background()
	var rs resource.SchemaResponse
	(&globalSettingsResource{}).Schema(ctx, resource.SchemaRequest{}, &rs)
	if diags := rs.Schema.ValidateImplementation(ctx); diags.HasError() {
		t.Fatalf("resource schema: %v", diags)
	}
	if _, ok := rs.Schema.Attributes["path"]; ok {
		t.Fatal("the resource must not have a path attribute")
	}

	var ds datasource.SchemaResponse
	(&globalSettingsDataSource{}).Schema(ctx, datasource.SchemaRequest{}, &ds)
	if diags := ds.Schema.ValidateImplementation(ctx); diags.HasError() {
		t.Fatalf("data source schema: %v", diags)
	}
	var fs datasource.SchemaResponse
	(&fileGlobalSettingsDataSource{}).Schema(ctx, datasource.SchemaRequest{}, &fs)
	if diags := fs.Schema.ValidateImplementation(ctx); diags.HasError() {
		t.Fatalf("file data source schema: %v", diags)
	}
	for name, attr := range fs.Schema.Attributes {
		if attr.IsRequired() || attr.IsOptional() {
			t.Fatalf("file data source must have no arguments, %s is not computed", name)
		}
	}
}

func TestGlobalSettingsImportRejectsOtherIDs(t *testing.T) {
	var resp resource.ImportStateResponse
	(&globalSettingsResource{}).ImportState(context.Background(), resource.ImportStateRequest{ID: "platform/global"}, &resp)
	if !resp.Diagnostics.HasError() {
		t.Fatal("import ID must be the bucket name only")
	}
}
