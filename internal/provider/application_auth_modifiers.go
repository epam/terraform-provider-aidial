package provider

import (
	"context"
	"fmt"
	"net/url"

	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

// discoveryURLValidator checks that discovery_url is an absolute http or https
// URL with a host. DIAL Core decides every other rule, so nothing else is
// checked here.
type discoveryURLValidator struct{}

var _ validator.String = discoveryURLValidator{}

func (discoveryURLValidator) Description(context.Context) string {
	return "value must be an absolute http or https URL"
}

func (v discoveryURLValidator) MarkdownDescription(ctx context.Context) string {
	return v.Description(ctx)
}

func (discoveryURLValidator) ValidateString(_ context.Context, req validator.StringRequest, resp *validator.StringResponse) {
	if req.ConfigValue.IsNull() || req.ConfigValue.IsUnknown() {
		return
	}
	parsed, err := url.Parse(req.ConfigValue.ValueString())
	if err != nil || (parsed.Scheme != "http" && parsed.Scheme != "https") || parsed.Host == "" {
		resp.Diagnostics.AddAttributeError(req.Path, "Invalid discovery_url",
			fmt.Sprintf("discovery_url must be an absolute http or https URL, got %q.", req.ConfigValue.ValueString()))
	}
}

const oauthAuthType = "OAUTH"

// keepRegisteredClientValue keeps a value DIAL Core filled in (client_id,
// authorization_endpoint, token_endpoint of a dynamically registered client)
// across plans, but only while the service's authentication_type is OAUTH in
// both state and plan. Core 0.50.9 rejects a PUT of an existing OAUTH service
// that omits these fields, so the provider has to send them again. On any other
// type the plan stays unknown, so the value is not sent and reads back as null.
type keepRegisteredClientValue struct{}

var _ planmodifier.String = keepRegisteredClientValue{}

func (keepRegisteredClientValue) Description(context.Context) string {
	return "keeps the value DIAL Core registered while authentication_type is OAUTH"
}

func (m keepRegisteredClientValue) MarkdownDescription(ctx context.Context) string {
	return m.Description(ctx)
}

func (keepRegisteredClientValue) PlanModifyString(ctx context.Context, req planmodifier.StringRequest, resp *planmodifier.StringResponse) {
	if req.State.Raw.IsNull() || !req.PlanValue.IsUnknown() || req.StateValue.IsNull() || req.StateValue.IsUnknown() {
		return
	}
	typePath := req.Path.ParentPath().AtName("authentication_type")
	var planType, stateType types.String
	if resp.Diagnostics.Append(req.Plan.GetAttribute(ctx, typePath, &planType)...); resp.Diagnostics.HasError() {
		return
	}
	if resp.Diagnostics.Append(req.State.GetAttribute(ctx, typePath, &stateType)...); resp.Diagnostics.HasError() {
		return
	}
	if planType.IsNull() || planType.IsUnknown() || stateType.IsNull() || stateType.IsUnknown() {
		return
	}
	if planType.ValueString() == oauthAuthType && stateType.ValueString() == oauthAuthType {
		resp.PlanValue = req.StateValue
	}
}

// replaceOnDiscoveryURLChange forces replacement of the application when the
// discovery_url of an existing service changes from one value to another: Core
// 0.50.9 registers a client only on create. Adding or removing the value, and
// new services, are in-place updates.
type replaceOnDiscoveryURLChange struct{}

var _ planmodifier.String = replaceOnDiscoveryURLChange{}

func (replaceOnDiscoveryURLChange) Description(context.Context) string {
	return "forces replacement when discovery_url changes from one value to another"
}

func (m replaceOnDiscoveryURLChange) MarkdownDescription(ctx context.Context) string {
	return m.Description(ctx)
}

func (replaceOnDiscoveryURLChange) PlanModifyString(_ context.Context, req planmodifier.StringRequest, resp *planmodifier.StringResponse) {
	if req.State.Raw.IsNull() || req.Plan.Raw.IsNull() {
		return
	}
	if req.StateValue.IsNull() || req.StateValue.IsUnknown() || req.PlanValue.IsNull() || req.PlanValue.IsUnknown() {
		return
	}
	if req.StateValue.ValueString() != req.PlanValue.ValueString() {
		resp.RequiresReplace = true
	}
}
