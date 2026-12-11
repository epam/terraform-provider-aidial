package client

import (
	"bytes"
	"context"
	"encoding/json"
	"strings"
)

// policyAllObjects is the JSON string DIAL Core uses for "every deployment".
// Core rejects it inside a list (["*"] is a 400), so it is only sent bare.
const policyAllObjects = "*"

// PolicyObject is the `object` of a policy: the deployments (or "@<package>"
// references) it applies to. DIAL Core accepts either a string ("*" or
// "@<package>") or a non-empty list of names. The Go value is always a list: a
// bare string is read as a one-element list, and the list ["*"] is written as
// the bare string "*".
type PolicyObject []string

// MarshalJSON writes ["*"] as "*" and every other list as an array.
func (o PolicyObject) MarshalJSON() ([]byte, error) {
	if len(o) == 1 && o[0] == policyAllObjects {
		return json.Marshal(policyAllObjects)
	}
	return json.Marshal([]string(o))
}

// UnmarshalJSON reads a string as a one-element list.
func (o *PolicyObject) UnmarshalJSON(data []byte) error {
	data = bytes.TrimSpace(data)
	if len(data) > 0 && data[0] == '"' {
		var single string
		if err := json.Unmarshal(data, &single); err != nil {
			return err
		}
		*o = PolicyObject{single}
		return nil
	}
	var list []string
	if err := json.Unmarshal(data, &list); err != nil {
		return err
	}
	*o = list
	return nil
}

// PolicyAmounts is the `cost` of a policy: the amount per window. DIAL Core
// needs at least one of the two.
type PolicyAmounts struct {
	Day   *float64 `json:"day,omitempty"`
	Month *float64 `json:"month,omitempty"`
}

// PolicySubjectRule selects the callers a policy or an assignment applies to.
type PolicySubjectRule struct {
	Function *string   `json:"function,omitempty"`
	Source   *string   `json:"source,omitempty"`
	Targets  *[]string `json:"targets,omitempty"`
}

// Policy mirrors DIAL Core's Policy. Optional fields are pointers so that "not
// set" (omitted from the request) stays distinct from an explicit empty value.
//
// `id` and `costObject` are not modelled: Core derives both from the path and
// answers 422 when the body disagrees. `attachedTo` belongs to assignments, and
// `broker`, `harness` and `packages` are rejected by Core 0.51.0 ("not
// supported yet").
type Policy struct {
	Kind        *string              `json:"kind,omitempty"`
	Quantity    *string              `json:"quantity,omitempty"`
	Per         *[]string            `json:"per,omitempty"`
	Object      PolicyObject         `json:"object,omitempty"`
	Cost        *PolicyAmounts       `json:"cost,omitempty"`
	Priority    *int64               `json:"priority,omitempty"`
	DisplayName *string              `json:"displayName,omitempty"`
	Subject     *[]PolicySubjectRule `json:"subject,omitempty"`
}

// PolicyAssignment mirrors DIAL Core's PolicyAssignment. `id` is not modelled
// (Core derives it from the path). CostObject is filled by SavePolicyAssignment
// from the path folder, because Core requires it in the body.
type PolicyAssignment struct {
	CostObject  *string              `json:"costObject,omitempty"`
	Policy      *string              `json:"policy,omitempty"`
	Subject     *[]PolicySubjectRule `json:"subject,omitempty"`
	Description *string              `json:"description,omitempty"`
	Ticket      *string              `json:"ticket,omitempty"`
	Source      *string              `json:"source,omitempty"`
	DisplayName *string              `json:"displayName,omitempty"`
	ExpiresAt   *string              `json:"expiresAt,omitempty"`
	AttachedTo  *string              `json:"attachedTo,omitempty"`
}

// policyURL builds <baseURL>/v1/<collection>/{bucket}/{path}. Core reads the
// path as an optional cost-object folder and a name separated by "/", and
// rejects an encoded slash, so each segment is escaped on its own and the
// separator is kept, as for toolsets.
func (c *Client) policyURL(collection, bucket, path string) string {
	segments := strings.Split(path, "/")
	for i, segment := range segments {
		segments[i] = escapeSegment(segment)
	}
	return c.baseURL + "/v1/" + collection + "/" + escapeSegment(bucket) + "/" + strings.Join(segments, "/")
}

// GetPolicy reads a policy. A 404 returns (nil, nil).
func (c *Client) GetPolicy(ctx context.Context, bucket, path string) (*Policy, error) {
	return getResource[Policy](ctx, c, c.policyURL("policies", bucket, path))
}

// SavePolicy creates or replaces a policy.
func (c *Client) SavePolicy(ctx context.Context, bucket, path string, policy *Policy) error {
	return saveResource(ctx, c, c.policyURL("policies", bucket, path), policy)
}

// DeletePolicy removes a policy. A 404 is success. Core answers 409 while an
// assignment references the policy.
func (c *Client) DeletePolicy(ctx context.Context, bucket, path string) error {
	return deleteResource(ctx, c, c.policyURL("policies", bucket, path))
}

// GetPolicyAssignment reads a policy assignment. A 404 returns (nil, nil).
func (c *Client) GetPolicyAssignment(ctx context.Context, bucket, path string) (*PolicyAssignment, error) {
	return getResource[PolicyAssignment](ctx, c, c.policyURL("policy_assignments", bucket, path))
}

// SavePolicyAssignment creates or replaces an assignment. Core requires the
// body's costObject to equal the folder of the path, so it is set from there
// and any value on the argument is overwritten. The argument is not modified.
func (c *Client) SavePolicyAssignment(ctx context.Context, bucket, path string, assignment *PolicyAssignment) error {
	body := *assignment
	costObject, _, _ := strings.Cut(path, "/")
	body.CostObject = &costObject
	return saveResource(ctx, c, c.policyURL("policy_assignments", bucket, path), &body)
}

// DeletePolicyAssignment removes an assignment. A 404 is success.
func (c *Client) DeletePolicyAssignment(ctx context.Context, bucket, path string) error {
	return deleteResource(ctx, c, c.policyURL("policy_assignments", bucket, path))
}
