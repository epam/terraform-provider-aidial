package provider

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/epam/terraform-provider-aidial/internal/client"
	"github.com/hashicorp/terraform-plugin-framework-validators/listvalidator"
	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	resourceschema "github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

// This file holds what aidial_policy and aidial_policy_assignment share: the
// path validators, the subject-rule schema and mapping, the import helper and
// the preview note. Both resources map to DIAL Core's preview policy API.

const (
	policyKindBudget = "budget"
	policyKindCap    = "cap"

	policyPreviewNote = "**Preview:** the DIAL Core policy API is a preview (added in DIAL Core 0.51.0) and may change."
)

var (
	policyKinds      = []string{policyKindBudget, policyKindCap}
	policyQuantities = []string{"cost", "tokens", "requests"}
	policyPerValues  = []string{"subject", "object"}

	policySubjectType = types.ObjectType{AttrTypes: ruleAttrs}
	policyCostAttrs   = map[string]attr.Type{"day": types.Float64Type, "month": types.Float64Type}
)

// policyPathValidator checks the shape of a policy or assignment path: between
// min and max non-empty segments separated by "/". DIAL Core allows at most one
// folder level, which is the cost object.
type policyPathValidator struct {
	min, max int
	what     string
}

func (v policyPathValidator) Description(context.Context) string {
	return v.what
}

func (v policyPathValidator) MarkdownDescription(ctx context.Context) string {
	return v.Description(ctx)
}

func (v policyPathValidator) ValidateString(_ context.Context, req validator.StringRequest, resp *validator.StringResponse) {
	if req.ConfigValue.IsNull() || req.ConfigValue.IsUnknown() {
		return
	}
	segments := strings.Split(req.ConfigValue.ValueString(), "/")
	valid := len(segments) >= v.min && len(segments) <= v.max
	for _, segment := range segments {
		if segment == "" {
			valid = false
		}
	}
	if !valid {
		resp.Diagnostics.AddAttributeError(req.Path, "Invalid path",
			fmt.Sprintf("Got %q, but the path must be %s, with no empty parts.", req.ConfigValue.ValueString(), v.what))
	}
}

func policyPathValidation() validator.String {
	return policyPathValidator{min: 1, max: 2, what: "<name> or <costObject>/<name>"}
}

func policyAssignmentPathValidation() validator.String {
	return policyPathValidator{min: 2, max: 2, what: "<costObject>/<id>"}
}

// rfc3339Validator checks that a string is an RFC 3339 date-time with an offset,
// which is what DIAL Core accepts for expiresAt.
type rfc3339Validator struct{}

func (rfc3339Validator) Description(context.Context) string {
	return "an RFC 3339 date-time with an offset, for example 2027-01-01T00:00:00Z"
}

func (v rfc3339Validator) MarkdownDescription(ctx context.Context) string {
	return v.Description(ctx)
}

func (v rfc3339Validator) ValidateString(ctx context.Context, req validator.StringRequest, resp *validator.StringResponse) {
	if req.ConfigValue.IsNull() || req.ConfigValue.IsUnknown() {
		return
	}
	if _, err := time.Parse(time.RFC3339, req.ConfigValue.ValueString()); err != nil {
		resp.Diagnostics.AddAttributeError(req.Path, "Invalid date-time",
			fmt.Sprintf("Got %q, but the value must be %s.", req.ConfigValue.ValueString(), v.Description(ctx)))
	}
}

// policySubjectResourceAttribute is the `subject` list of a resource.
func policySubjectResourceAttribute(description string) resourceschema.ListNestedAttribute {
	return resourceschema.ListNestedAttribute{
		Optional:    true,
		Description: description,
		Validators:  []validator.List{listvalidator.SizeAtLeast(1)},
		NestedObject: resourceschema.NestedAttributeObject{
			Attributes: map[string]resourceschema.Attribute{
				"function": resourceschema.StringAttribute{
					Required:    true,
					Validators:  []validator.String{stringvalidator.OneOf(ruleFunctions...)},
					Description: "Rule function: `TRUE`, `FALSE`, `EQUAL`, `CONTAIN` or `REGEX`.",
				},
				"source":  resourceschema.StringAttribute{Optional: true, Description: "Claim or attribute the rule reads (for example `roles` or `sub`)."},
				"targets": resourceschema.ListAttribute{Optional: true, ElementType: types.StringType, Description: "Values the source is compared with, in order."},
			},
		},
	}
}

// policySubjectDataSourceAttribute is the computed `subject` list of a data source.
func policySubjectDataSourceAttribute(description string) schema.ListNestedAttribute {
	return schema.ListNestedAttribute{
		Computed:    true,
		Description: description,
		NestedObject: schema.NestedAttributeObject{
			Attributes: map[string]schema.Attribute{
				"function": schema.StringAttribute{Computed: true, Description: "Rule function."},
				"source":   schema.StringAttribute{Computed: true, Description: "Claim or attribute the rule reads."},
				"targets":  schema.ListAttribute{Computed: true, ElementType: types.StringType, Description: "Values the source is compared with."},
			},
		},
	}
}

// policySubjectToAPI maps the `subject` list. A null or unknown list is not sent.
func policySubjectToAPI(ctx context.Context, list types.List) (*[]client.PolicySubjectRule, diag.Diagnostics) {
	var diags diag.Diagnostics
	if list.IsNull() || list.IsUnknown() {
		return nil, diags
	}
	var rules []ruleModel
	diags.Append(list.ElementsAs(ctx, &rules, false)...)
	out := make([]client.PolicySubjectRule, 0, len(rules))
	for _, rule := range rules {
		apiRule := client.PolicySubjectRule{Function: stringPointer(rule.Function), Source: stringPointer(rule.Source)}
		if !rule.Targets.IsNull() && !rule.Targets.IsUnknown() {
			targets := []string{}
			diags.Append(rule.Targets.ElementsAs(ctx, &targets, false)...)
			apiRule.Targets = &targets
		}
		out = append(out, apiRule)
	}
	return &out, diags
}

// policySubjectFromAPI maps the API `subject` to state. A missing list is null.
// DIAL Core may omit an empty `targets`, so a configured empty list is kept.
func policySubjectFromAPI(ctx context.Context, prior types.List, rules *[]client.PolicySubjectRule) (types.List, diag.Diagnostics) {
	var diags diag.Diagnostics
	if rules == nil {
		return types.ListNull(policySubjectType), diags
	}
	priorRules := priorRulesByIndex(ctx, prior)
	items := make([]attr.Value, 0, len(*rules))
	for i, rule := range *rules {
		priorTargets := types.ListNull(types.StringType)
		if i < len(priorRules) {
			priorTargets = priorRules[i].Targets
		}
		targets, d := stringListFromAPI(ctx, priorTargets, rule.Targets)
		diags.Append(d...)
		obj, d := types.ObjectValueFrom(ctx, ruleAttrs, ruleModel{
			Function: stringValue(rule.Function),
			Source:   stringValue(rule.Source),
			Targets:  targets,
		})
		diags.Append(d...)
		items = append(items, obj)
	}
	list, d := types.ListValue(policySubjectType, items)
	diags.Append(d...)
	return list, diags
}

// policyImportState splits <bucket>/<path> at the first "/", so a policy in a
// cost-object folder keeps its folder in the path.
func policyImportState(ctx context.Context, typeName string, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	parts := strings.SplitN(req.ID, "/", 2)
	if len(parts) != 2 || parts[0] == "" || parts[1] == "" {
		resp.Diagnostics.AddError(
			"Invalid import ID",
			fmt.Sprintf("Use terraform import %s.example <bucket>/<path>.", typeName),
		)
		return
	}
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("id"), req.ID)...)
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("bucket"), parts[0])...)
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("path"), parts[1])...)
}

// costObjectOf returns the cost-object folder of a policy or assignment path.
func costObjectOf(p string) string {
	folder, _, _ := strings.Cut(p, "/")
	return folder
}
