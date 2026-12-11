package client

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestGetPolicyDecodesAndKeepsFolder(t *testing.T) {
	var gotPath, gotKey string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.EscapedPath()
		gotKey = r.Header.Get("Api-Key")
		for _, h := range []string{"If-Match", "If-None-Match"} {
			if r.Header.Get(h) != "" {
				t.Errorf("unexpected %s header", h)
			}
		}
		w.Write([]byte(`{"id":"proj1/pol1","priority":3,"kind":"budget","quantity":"cost","object":"*",
			"per":[],"cost":{"month":5.5},"costObject":"proj1","displayName":"P",
			"subject":[{"source":"roles","function":"EQUAL","targets":["admin"]}]}`))
	}))
	defer srv.Close()

	got, err := testClient(t, srv).GetPolicy(context.Background(), "platform", "proj1/pol1")
	if err != nil {
		t.Fatalf("GetPolicy: %v", err)
	}
	if gotPath != "/v1/policies/platform/proj1/pol1" || gotKey != "test-api-key" {
		t.Fatalf("unexpected request path %q or key %q", gotPath, gotKey)
	}
	if got == nil || *got.Kind != "budget" || *got.Priority != 3 || *got.DisplayName != "P" || *got.Cost.Month != 5.5 || got.Cost.Day != nil {
		t.Fatalf("scalars not decoded: %+v", got)
	}
	if got.Per == nil || len(*got.Per) != 0 {
		t.Fatalf("per [] must decode to an empty, non-nil list: %+v", got.Per)
	}
	if len(got.Object) != 1 || got.Object[0] != "*" {
		t.Fatalf(`object "*" must decode to ["*"]: %+v`, got.Object)
	}
	rule := (*got.Subject)[0]
	if *rule.Function != "EQUAL" || *rule.Source != "roles" || (*rule.Targets)[0] != "admin" {
		t.Fatalf("subject not decoded: %+v", rule)
	}
}

func TestGetPolicyObjectList(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Write([]byte(`{"object":["gpt","@pkg"]}`))
	}))
	defer srv.Close()
	got, err := testClient(t, srv).GetPolicy(context.Background(), "platform", "p")
	if err != nil || got == nil || len(got.Object) != 2 || got.Object[1] != "@pkg" {
		t.Fatalf("object list not decoded: %+v, %v", got, err)
	}
}

func TestPolicyNotFoundAndDelete404(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(404) }))
	defer srv.Close()
	c := testClient(t, srv)
	if got, err := c.GetPolicy(context.Background(), "platform", "p"); err != nil || got != nil {
		t.Fatalf("expected nil, nil; got %+v, %v", got, err)
	}
	if got, err := c.GetPolicyAssignment(context.Background(), "platform", "c/a"); err != nil || got != nil {
		t.Fatalf("expected nil, nil; got %+v, %v", got, err)
	}
	if err := c.DeletePolicy(context.Background(), "platform", "p"); err != nil {
		t.Fatalf("DeletePolicy 404 must succeed: %v", err)
	}
	if err := c.DeletePolicyAssignment(context.Background(), "platform", "c/a"); err != nil {
		t.Fatalf("DeletePolicyAssignment 404 must succeed: %v", err)
	}
}

func TestSavePolicyBody(t *testing.T) {
	var body map[string]any
	var method, gotPath string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		method, gotPath = r.Method, r.URL.EscapedPath()
		raw, _ := io.ReadAll(r.Body)
		if err := json.Unmarshal(raw, &body); err != nil {
			t.Errorf("bad body %q: %v", raw, err)
		}
		w.Write([]byte(`{"name":"proj1/p"}`))
	}))
	defer srv.Close()

	kind, quantity, name := "cap", "cost", "Cap"
	day := 10.0
	per := []string{"subject"}
	fn, src := "EQUAL", "roles"
	targets := []string{"admin"}
	rules := []PolicySubjectRule{{Function: &fn, Source: &src, Targets: &targets}}
	policy := &Policy{
		Kind: &kind, Quantity: &quantity, Per: &per, Object: PolicyObject{"gpt", "claude"},
		Cost: &PolicyAmounts{Day: &day}, DisplayName: &name, Subject: &rules,
	}
	if err := testClient(t, srv).SavePolicy(context.Background(), "platform", "proj1/p", policy); err != nil {
		t.Fatalf("SavePolicy: %v", err)
	}
	if method != http.MethodPut || gotPath != "/v1/policies/platform/proj1/p" {
		t.Fatalf("unexpected request %s %s", method, gotPath)
	}
	for _, forbidden := range []string{"id", "costObject", "priority", "attachedTo", "broker", "harness", "packages"} {
		if _, ok := body[forbidden]; ok {
			t.Errorf("body must not contain %q: %v", forbidden, body)
		}
	}
	if body["displayName"] != "Cap" || body["kind"] != "cap" {
		t.Fatalf("camelCase scalars missing: %v", body)
	}
	if obj, _ := body["object"].([]any); len(obj) != 2 {
		t.Fatalf("object must be an array: %v", body["object"])
	}
	if cost, _ := body["cost"].(map[string]any); cost["day"] != 10.0 || len(cost) != 1 {
		t.Fatalf("cost must send only day: %v", body["cost"])
	}
}

func TestPolicyObjectAllIsSentBare(t *testing.T) {
	cases := map[string]string{
		`["*"]`:       `"*"`,
		`["a","*"]`:   `["a","*"]`,
		`["@pkg"]`:    `["@pkg"]`,
		`["a","b"]`:   `["a","b"]`,
		`["*","*"]`:   `["*","*"]`,
		`["gpt-4o"]`:  `["gpt-4o"]`,
		`["* extra"]`: `["* extra"]`,
	}
	for in, want := range cases {
		var list PolicyObject
		if err := json.Unmarshal([]byte(in), &list); err != nil {
			t.Fatalf("unmarshal %s: %v", in, err)
		}
		got, err := json.Marshal(list)
		if err != nil || string(got) != want {
			t.Errorf("marshal %s = %s, %v; want %s", in, got, err, want)
		}
	}
}

func TestPolicyBudgetSendsPriorityAndPerEmpty(t *testing.T) {
	var body map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(raw, &body)
		w.Write([]byte(`{"name":"b"}`))
	}))
	defer srv.Close()
	kind, quantity := "budget", "cost"
	month, priority := 5.0, int64(2)
	per := []string{}
	policy := &Policy{Kind: &kind, Quantity: &quantity, Per: &per, Object: PolicyObject{"*"}, Cost: &PolicyAmounts{Month: &month}, Priority: &priority}
	if err := testClient(t, srv).SavePolicy(context.Background(), "platform", "b", policy); err != nil {
		t.Fatalf("SavePolicy: %v", err)
	}
	if body["object"] != "*" || body["priority"] != 2.0 {
		t.Fatalf(`object must be "*" and priority 2: %v`, body)
	}
	if per, ok := body["per"].([]any); !ok || len(per) != 0 {
		t.Fatalf("an empty per must be sent as []: %v", body["per"])
	}
}

func TestSavePolicyAssignmentDerivesCostObject(t *testing.T) {
	var body map[string]any
	var gotPath string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.EscapedPath()
		raw, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(raw, &body)
		w.Write([]byte(`{"name":"proj1/a1"}`))
	}))
	defer srv.Close()

	policy, wrong := "bud1", "ignored"
	assignment := &PolicyAssignment{Policy: &policy, CostObject: &wrong}
	if err := testClient(t, srv).SavePolicyAssignment(context.Background(), "platform", "proj1/a1", assignment); err != nil {
		t.Fatalf("SavePolicyAssignment: %v", err)
	}
	if gotPath != "/v1/policy_assignments/platform/proj1/a1" {
		t.Fatalf("unexpected path %q", gotPath)
	}
	if body["costObject"] != "proj1" || body["policy"] != "bud1" {
		t.Fatalf("costObject must come from the path: %v", body)
	}
	if _, ok := body["id"]; ok {
		t.Errorf("body must not contain id: %v", body)
	}
	if *assignment.CostObject != "ignored" {
		t.Errorf("the argument must not be modified")
	}
}

func TestPolicyPathSegmentsAreEscaped(t *testing.T) {
	var gotPath string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.EscapedPath()
		w.WriteHeader(404)
	}))
	defer srv.Close()
	if _, err := testClient(t, srv).GetPolicy(context.Background(), "platform", "my proj/p?x"); err != nil {
		t.Fatalf("GetPolicy: %v", err)
	}
	if gotPath != "/v1/policies/platform/my%20proj/p%3Fx" {
		t.Fatalf("segments must be escaped and the separator kept: %q", gotPath)
	}
}

func TestPolicyErrorsCarryStatusAndBody(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodDelete {
			w.WriteHeader(409)
			w.Write([]byte("Policy 'bud1' is referenced by 2 assignment(s)"))
			return
		}
		w.WriteHeader(422)
		w.Write([]byte("a cap has no priority"))
	}))
	defer srv.Close()
	c := testClient(t, srv)
	err := c.SavePolicy(context.Background(), "platform", "p", &Policy{})
	if err == nil || !strings.Contains(err.Error(), "422") || !strings.Contains(err.Error(), "a cap has no priority") {
		t.Fatalf("422 error must carry status and body: %v", err)
	}
	err = c.DeletePolicy(context.Background(), "platform", "bud1")
	if err == nil || !strings.Contains(err.Error(), "409") || !strings.Contains(err.Error(), "referenced by 2") {
		t.Fatalf("409 error must carry status and body: %v", err)
	}
}
