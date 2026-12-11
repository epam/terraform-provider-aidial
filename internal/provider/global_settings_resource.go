package provider

import (
	"context"
	"fmt"

	"github.com/epam/terraform-provider-aidial/internal/client"
	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/boolplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/listplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/objectplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/setplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-framework/types/basetypes"
)

var (
	_ resource.Resource                = &globalSettingsResource{}
	_ resource.ResourceWithImportState = &globalSettingsResource{}
)

const globalSettingsPathSegment = "global"

// defaultObjectAsOptions is for decoding objects whose attributes are never unknown after planning.
var defaultObjectAsOptions = basetypes.ObjectAsOptions{}

var (
	weekDays        = []string{"Mon", "Tue", "Wed", "Thu", "Fri", "Sat", "Sun"}
	spendingModes   = []string{"off", "shadow", "enforce"}
	ruleFunctions   = []string{"TRUE", "FALSE", "EQUAL", "CONTAIN", "REGEX"}
	rateLimitAttrs  = map[string]attr.Type{"reset_time": types.StringType, "timezone": types.StringType, "week_start_day": types.StringType}
	spendingAttrs   = map[string]attr.Type{"default_cost_object": types.StringType, "mode": types.StringType, "auto_budget_selection": types.BoolType, "budget_mandatory": types.BoolType}
	ruleAttrs       = map[string]attr.Type{"function": types.StringType, "source": types.StringType, "targets": types.ListType{ElemType: types.StringType}}
	analyticsAttrs  = map[string]attr.Type{"secured_subject": types.ListType{ElemType: types.ObjectType{AttrTypes: ruleAttrs}}}
	securedSubjType = types.ListType{ElemType: types.ObjectType{AttrTypes: ruleAttrs}}
)

type globalSettingsResource struct {
	client *client.Client
}

// globalSettingsModel is the state of the aidial_global_settings resource.
type globalSettingsModel struct {
	ID     types.String `tfsdk:"id"`
	Bucket types.String `tfsdk:"bucket"`

	globalSettingsBody
}

// globalSettingsBody holds every attribute of the global settings except their
// identity. The resource and both data sources share it.
type globalSettingsBody struct {
	GlobalInterceptors  types.List   `tfsdk:"global_interceptors"`
	RetriableErrorCodes types.Set    `tfsdk:"retriable_error_codes"`
	RateLimitSchedule   types.Object `tfsdk:"rate_limit_schedule"`
	SpendingLimits      types.Object `tfsdk:"spending_limits"`
	Analytics           types.Object `tfsdk:"analytics"`
}

type rateLimitScheduleModel struct {
	ResetTime    types.String `tfsdk:"reset_time"`
	Timezone     types.String `tfsdk:"timezone"`
	WeekStartDay types.String `tfsdk:"week_start_day"`
}

type spendingLimitsModel struct {
	DefaultCostObject   types.String `tfsdk:"default_cost_object"`
	Mode                types.String `tfsdk:"mode"`
	AutoBudgetSelection types.Bool   `tfsdk:"auto_budget_selection"`
	BudgetMandatory     types.Bool   `tfsdk:"budget_mandatory"`
}

type analyticsModel struct {
	SecuredSubject types.List `tfsdk:"secured_subject"`
}

type ruleModel struct {
	Function types.String `tfsdk:"function"`
	Source   types.String `tfsdk:"source"`
	Targets  types.List   `tfsdk:"targets"`
}

func (r *globalSettingsResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_global_settings"
}

func (r *globalSettingsResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	// DIAL Core fills in a default for everything that is not sent (empty lists,
	// a UTC/Mon/00:00 schedule, spending mode "off" with cost object "ORG"), so
	// these attributes are computed too. UseStateForUnknown keeps them stable.
	opt := func(description string) schema.StringAttribute {
		return schema.StringAttribute{Optional: true, Computed: true, PlanModifiers: []planmodifier.String{stringplanmodifier.UseStateForUnknown()}, Description: description}
	}
	flag := func(description string) schema.BoolAttribute {
		return schema.BoolAttribute{Optional: true, Computed: true, PlanModifiers: []planmodifier.Bool{boolplanmodifier.UseStateForUnknown()}, Description: description}
	}

	resp.Schema = schema.Schema{
		MarkdownDescription: "Manages the DIAL Core global settings (`PUT /v1/settings/{bucket}/global`): a singleton document with Core-wide settings. There is one per bucket, so only one `aidial_global_settings` should exist. **Preview:** the DIAL Core settings API is a preview and may change. DIAL Core fills in a default for every setting that is not sent, and the defaults are read back into state. A PUT replaces the whole document, so settings this resource does not model are dropped on the next apply, and `terraform destroy` deletes the document.",
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				Computed:      true,
				PlanModifiers: []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
				Description:   "Resource identifier in the form <bucket>/global.",
			},
			"bucket": schema.StringAttribute{
				Required:      true,
				Validators:    []validator.String{stringvalidator.OneOf(platformBucket)},
				PlanModifiers: []planmodifier.String{stringplanmodifier.RequiresReplace()},
				Description:   "Target DIAL bucket. Must be \"platform\". The path is always `global`.",
			},
			"global_interceptors": schema.ListAttribute{
				Optional:      true,
				Computed:      true,
				ElementType:   types.StringType,
				PlanModifiers: []planmodifier.List{listplanmodifier.UseStateForUnknown()},
				Description:   "Names of interceptors applied to every request, in order. DIAL Core defaults to none.",
			},
			"retriable_error_codes": schema.SetAttribute{
				Optional:      true,
				Computed:      true,
				ElementType:   types.Int64Type,
				PlanModifiers: []planmodifier.Set{setplanmodifier.UseStateForUnknown()},
				Description:   "HTTP status codes of upstream responses that DIAL Core retries. DIAL Core defaults to none.",
			},
			"rate_limit_schedule": schema.SingleNestedAttribute{
				Optional:      true,
				Computed:      true,
				PlanModifiers: []planmodifier.Object{objectplanmodifier.UseStateForUnknown()},
				Description:   "When and in which timezone DIAL Core resets rate limits. DIAL Core defaults to `00:00` in `UTC`, with weeks starting on `Mon`.",
				Attributes: map[string]schema.Attribute{
					"reset_time": opt("Time of day of the reset (for example `00:00`)."),
					"timezone":   opt("IANA timezone id of the reset (for example `UTC` or `Europe/Warsaw`)."),
					"week_start_day": schema.StringAttribute{
						Optional:      true,
						Computed:      true,
						Validators:    []validator.String{stringvalidator.OneOf(weekDays...)},
						PlanModifiers: []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
						Description:   "First day of the week: one of `Mon`, `Tue`, `Wed`, `Thu`, `Fri`, `Sat`, `Sun`.",
					},
				},
			},
			"spending_limits": schema.SingleNestedAttribute{
				Optional:      true,
				Computed:      true,
				PlanModifiers: []planmodifier.Object{objectplanmodifier.UseStateForUnknown()},
				Description:   "Spending-limit enforcement. DIAL Core defaults to mode `off`, cost object `ORG`, automatic budget selection on and no mandatory budget.",
				Attributes: map[string]schema.Attribute{
					"default_cost_object": opt("Cost object used when a request names none."),
					"mode": schema.StringAttribute{
						Optional:      true,
						Computed:      true,
						Validators:    []validator.String{stringvalidator.OneOf(spendingModes...)},
						PlanModifiers: []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
						Description:   "Enforcement mode: `off`, `shadow` or `enforce`.",
					},
					"auto_budget_selection": flag("Whether DIAL Core selects a budget automatically."),
					"budget_mandatory":      flag("Whether a request must name a budget."),
				},
			},
			"analytics": schema.SingleNestedAttribute{
				Optional:      true,
				Computed:      true,
				PlanModifiers: []planmodifier.Object{objectplanmodifier.UseStateForUnknown()},
				Description:   "Analytics settings.",
				Attributes: map[string]schema.Attribute{
					"secured_subject": schema.ListNestedAttribute{
						Optional:      true,
						Computed:      true,
						PlanModifiers: []planmodifier.List{listplanmodifier.UseStateForUnknown()},
						Description:   "Rules selecting the subjects whose analytics records are secured. DIAL Core defaults to none.",
						NestedObject: schema.NestedAttributeObject{
							Attributes: map[string]schema.Attribute{
								"function": schema.StringAttribute{
									Required:    true,
									Validators:  []validator.String{stringvalidator.OneOf(ruleFunctions...)},
									Description: "Rule function: `TRUE`, `FALSE`, `EQUAL`, `CONTAIN` or `REGEX`.",
								},
								"source":  schema.StringAttribute{Required: true, Description: "Claim or attribute the rule reads."},
								"targets": schema.ListAttribute{Optional: true, ElementType: types.StringType, Description: "Values the source is compared with. DIAL Core requires at least one for `EQUAL`, `CONTAIN` and `REGEX`; the provider does not check that."},
							},
						},
					},
				},
			},
		},
	}
}

func (r *globalSettingsResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
	if req.ProviderData == nil {
		return
	}
	c, ok := req.ProviderData.(*client.Client)
	if !ok {
		resp.Diagnostics.AddError("Invalid provider data", "Expected *client.Client")
		return
	}
	r.client = c
}

// globalSettingsToAPI builds the request body. Null and unknown attributes are
// not sent; a configured empty list is sent as [].
func globalSettingsToAPI(ctx context.Context, body globalSettingsBody) (*client.GlobalSettings, diag.Diagnostics) {
	var diags diag.Diagnostics
	out := &client.GlobalSettings{}

	if !body.GlobalInterceptors.IsNull() && !body.GlobalInterceptors.IsUnknown() {
		values := []string{}
		diags.Append(body.GlobalInterceptors.ElementsAs(ctx, &values, false)...)
		out.GlobalInterceptors = &values
	}
	if !body.RetriableErrorCodes.IsNull() && !body.RetriableErrorCodes.IsUnknown() {
		values := []int64{}
		diags.Append(body.RetriableErrorCodes.ElementsAs(ctx, &values, false)...)
		out.RetriableErrorCodes = &values
	}

	if !body.RateLimitSchedule.IsNull() && !body.RateLimitSchedule.IsUnknown() {
		var m rateLimitScheduleModel
		diags.Append(body.RateLimitSchedule.As(ctx, &m, defaultObjectAsOptions)...)
		out.RateLimitSchedule = &client.RateLimitSchedule{
			ResetTime:    stringPointer(m.ResetTime),
			Timezone:     stringPointer(m.Timezone),
			WeekStartDay: stringPointer(m.WeekStartDay),
		}
	}

	if !body.SpendingLimits.IsNull() && !body.SpendingLimits.IsUnknown() {
		var m spendingLimitsModel
		diags.Append(body.SpendingLimits.As(ctx, &m, defaultObjectAsOptions)...)
		out.SpendingLimits = &client.SpendingLimits{
			DefaultCostObject:   stringPointer(m.DefaultCostObject),
			Mode:                stringPointer(m.Mode),
			AutoBudgetSelection: boolPointer(m.AutoBudgetSelection),
			BudgetMandatory:     boolPointer(m.BudgetMandatory),
		}
	}

	if !body.Analytics.IsNull() && !body.Analytics.IsUnknown() {
		var m analyticsModel
		diags.Append(body.Analytics.As(ctx, &m, defaultObjectAsOptions)...)
		analytics := &client.GlobalAnalyticsConfig{}
		if !m.SecuredSubject.IsNull() && !m.SecuredSubject.IsUnknown() {
			var rules []ruleModel
			diags.Append(m.SecuredSubject.ElementsAs(ctx, &rules, false)...)
			apiRules := make([]client.GlobalSettingsRule, 0, len(rules))
			for _, rule := range rules {
				apiRule := client.GlobalSettingsRule{Function: stringPointer(rule.Function), Source: stringPointer(rule.Source)}
				if !rule.Targets.IsNull() && !rule.Targets.IsUnknown() {
					targets := []string{}
					diags.Append(rule.Targets.ElementsAs(ctx, &targets, false)...)
					apiRule.Targets = &targets
				}
				apiRules = append(apiRules, apiRule)
			}
			analytics.SecuredSubject = &apiRules
		}
		out.Analytics = analytics
	}

	return out, diags
}

// stringListFromAPI maps an optional API list. A missing list is null, except
// that a configured empty list is kept, because DIAL Core may omit an empty
// rule `targets` and null and [] must not plan a change.
func stringListFromAPI(ctx context.Context, prior types.List, values *[]string) (types.List, diag.Diagnostics) {
	if values == nil {
		if !prior.IsNull() && !prior.IsUnknown() && len(prior.Elements()) == 0 {
			return prior, nil
		}
		return types.ListNull(types.StringType), nil
	}
	return types.ListValueFrom(ctx, types.StringType, *values)
}

// globalSettingsFromAPI maps the API document to state. DIAL Core fills in a
// default for everything that is not sent, so a missing field is only null when
// the API really omits it (rule targets).
func globalSettingsFromAPI(ctx context.Context, prior globalSettingsBody, api *client.GlobalSettings) (globalSettingsBody, diag.Diagnostics) {
	var diags diag.Diagnostics
	var d diag.Diagnostics
	out := globalSettingsBody{}

	out.GlobalInterceptors = types.ListNull(types.StringType)
	if api.GlobalInterceptors != nil {
		out.GlobalInterceptors, d = types.ListValueFrom(ctx, types.StringType, *api.GlobalInterceptors)
		diags.Append(d...)
	}

	out.RetriableErrorCodes = types.SetNull(types.Int64Type)
	if api.RetriableErrorCodes != nil {
		out.RetriableErrorCodes, d = types.SetValueFrom(ctx, types.Int64Type, *api.RetriableErrorCodes)
		diags.Append(d...)
	}

	out.RateLimitSchedule = types.ObjectNull(rateLimitAttrs)
	if s := api.RateLimitSchedule; s != nil {
		out.RateLimitSchedule, d = types.ObjectValueFrom(ctx, rateLimitAttrs, rateLimitScheduleModel{
			ResetTime:    stringValue(s.ResetTime),
			Timezone:     stringValue(s.Timezone),
			WeekStartDay: stringValue(s.WeekStartDay),
		})
		diags.Append(d...)
	}

	out.SpendingLimits = types.ObjectNull(spendingAttrs)
	if s := api.SpendingLimits; s != nil {
		out.SpendingLimits, d = types.ObjectValueFrom(ctx, spendingAttrs, spendingLimitsModel{
			DefaultCostObject:   stringValue(s.DefaultCostObject),
			Mode:                stringValue(s.Mode),
			AutoBudgetSelection: boolValue(s.AutoBudgetSelection),
			BudgetMandatory:     boolValue(s.BudgetMandatory),
		})
		diags.Append(d...)
	}

	out.Analytics = types.ObjectNull(analyticsAttrs)
	if a := api.Analytics; a != nil {
		rules := types.ListNull(securedSubjType.ElemType)
		if a.SecuredSubject != nil {
			var priorAnalytics analyticsModel
			if !prior.Analytics.IsNull() && !prior.Analytics.IsUnknown() {
				diags.Append(prior.Analytics.As(ctx, &priorAnalytics, defaultObjectAsOptions)...)
			}
			priorRules := priorRulesByIndex(ctx, priorAnalytics.SecuredSubject)
			items := make([]attr.Value, 0, len(*a.SecuredSubject))
			for i, rule := range *a.SecuredSubject {
				priorTargets := types.ListNull(types.StringType)
				if i < len(priorRules) {
					priorTargets = priorRules[i].Targets
				}
				targets, td := stringListFromAPI(ctx, priorTargets, rule.Targets)
				diags.Append(td...)
				obj, od := types.ObjectValueFrom(ctx, ruleAttrs, ruleModel{
					Function: stringValue(rule.Function),
					Source:   stringValue(rule.Source),
					Targets:  targets,
				})
				diags.Append(od...)
				items = append(items, obj)
			}
			rules, d = types.ListValue(securedSubjType.ElemType, items)
			diags.Append(d...)
		}
		out.Analytics, d = types.ObjectValueFrom(ctx, analyticsAttrs, analyticsModel{SecuredSubject: rules})
		diags.Append(d...)
	}

	return out, diags
}

// priorRulesByIndex decodes the prior secured_subject list, or returns nil when it is unusable.
func priorRulesByIndex(ctx context.Context, prior types.List) []ruleModel {
	if prior.IsNull() || prior.IsUnknown() {
		return nil
	}
	var rules []ruleModel
	if diags := prior.ElementsAs(ctx, &rules, false); diags.HasError() {
		return nil
	}
	return rules
}

func (r *globalSettingsResource) save(ctx context.Context, plan *globalSettingsModel, action string, diags *diag.Diagnostics) bool {
	bucket := plan.Bucket.ValueString()

	body, d := globalSettingsToAPI(ctx, plan.globalSettingsBody)
	diags.Append(d...)
	if diags.HasError() {
		return false
	}

	if err := r.client.SaveGlobalSettings(ctx, bucket, body); err != nil {
		diags.AddError("Failed to "+action+" global settings", err.Error())
		return false
	}

	saved, err := r.client.GetGlobalSettings(ctx, bucket)
	if err != nil {
		diags.AddError("Failed to read global settings after "+action, err.Error())
		return false
	}
	if saved == nil {
		diags.AddError("Global settings not found after "+action, "The API returned success but the global settings could not be read.")
		return false
	}

	mapped, d := globalSettingsFromAPI(ctx, plan.globalSettingsBody, saved)
	diags.Append(d...)
	if diags.HasError() {
		return false
	}
	plan.globalSettingsBody = mapped
	plan.ID = types.StringValue(bucket + "/" + globalSettingsPathSegment)
	return true
}

func (r *globalSettingsResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var plan globalSettingsModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}
	if r.save(ctx, &plan, "create", &resp.Diagnostics) {
		resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
	}
}

func (r *globalSettingsResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state globalSettingsModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	api, err := r.client.GetGlobalSettings(ctx, state.Bucket.ValueString())
	if err != nil {
		resp.Diagnostics.AddError("Failed to read global settings", err.Error())
		return
	}
	if api == nil {
		resp.State.RemoveResource(ctx)
		return
	}

	mapped, d := globalSettingsFromAPI(ctx, state.globalSettingsBody, api)
	resp.Diagnostics.Append(d...)
	if resp.Diagnostics.HasError() {
		return
	}
	state.globalSettingsBody = mapped
	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
}

func (r *globalSettingsResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var plan globalSettingsModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}
	if r.save(ctx, &plan, "update", &resp.Diagnostics) {
		resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
	}
}

func (r *globalSettingsResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var state globalSettingsModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	if err := r.client.DeleteGlobalSettings(ctx, state.Bucket.ValueString()); err != nil {
		resp.Diagnostics.AddError("Failed to delete global settings", err.Error())
	}
}

// ImportState takes the bucket name: terraform import aidial_global_settings.x platform.
func (r *globalSettingsResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	if req.ID != platformBucket {
		resp.Diagnostics.AddError(
			"Invalid import ID",
			fmt.Sprintf("Use terraform import aidial_global_settings.example %s. The global settings are a singleton, so the ID is the bucket name.", platformBucket),
		)
		return
	}
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("id"), req.ID+"/"+globalSettingsPathSegment)...)
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("bucket"), req.ID)...)
}
