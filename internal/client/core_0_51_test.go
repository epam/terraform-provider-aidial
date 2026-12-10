package client

import (
	"encoding/json"
	"testing"
)

func roundTripKeys(t *testing.T, v any) map[string]any {
	t.Helper()
	out, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	m := map[string]any{}
	if err := json.Unmarshal(out, &m); err != nil {
		t.Fatal(err)
	}
	return m
}

// DIAL Core 0.51.0 adds analyticsSecured to models, interceptors and aliases,
// and analytics_secured to applications and toolsets (snake_case resources).
func TestAnalyticsSecuredJSON(t *testing.T) {
	yes := true
	for name, tc := range map[string]struct {
		value any
		key   string
	}{
		"model":       {Model{Name: "m", AnalyticsSecured: &yes}, "analyticsSecured"},
		"interceptor": {Interceptor{Name: "i", AnalyticsSecured: &yes}, "analyticsSecured"},
		"alias":       {Alias{Name: "a", AnalyticsSecured: &yes}, "analyticsSecured"},
		"application": {Application{Name: "a", AnalyticsSecured: &yes}, "analytics_secured"},
		"toolset":     {ToolSet{Name: "t", AnalyticsSecured: &yes}, "analytics_secured"},
	} {
		if got := roundTripKeys(t, tc.value)[tc.key]; got != true {
			t.Errorf("%s: %s = %v, want true", name, tc.key, got)
		}
	}
	for name, v := range map[string]any{"model": Model{Name: "m"}, "application": Application{Name: "a"}} {
		m := roundTripKeys(t, v)
		if _, ok := m["analyticsSecured"]; ok {
			t.Errorf("%s: analyticsSecured must be omitted when unset", name)
		}
		if _, ok := m["analytics_secured"]; ok {
			t.Errorf("%s: analytics_secured must be omitted when unset", name)
		}
	}
}

func TestApplicationResourceDependenciesJSON(t *testing.T) {
	in := `{"name":"a","resource_dependencies":[{"link_id":"docs","kind":"dial.resourceLink","access":["READ","WRITE"],"required":true,"delegate":false,"target":{"url":"files/public/policies/"}}]}`
	var got Application
	if err := json.Unmarshal([]byte(in), &got); err != nil {
		t.Fatal(err)
	}
	if len(got.ResourceDependencies) != 1 {
		t.Fatalf("dependencies not decoded: %+v", got)
	}
	d := got.ResourceDependencies[0]
	if *d.LinkID != "docs" || *d.Kind != "dial.resourceLink" || len(d.Access) != 2 || !*d.Required || *d.Delegate || *d.Target.URL != "files/public/policies/" {
		t.Fatalf("fields wrong: %+v", d)
	}
	deps, ok := roundTripKeys(t, got)["resource_dependencies"].([]any)
	if !ok || len(deps) != 1 || deps[0].(map[string]any)["target"].(map[string]any)["url"] != "files/public/policies/" {
		t.Fatalf("not encoded back: %v", deps)
	}
	if _, ok := roundTripKeys(t, Application{Name: "a"})["resource_dependencies"]; ok {
		t.Error("resource_dependencies must be omitted when unset")
	}
}

func TestKeyBudgetJSON(t *testing.T) {
	var got Key
	if err := json.Unmarshal([]byte(`{"project":"p","budget":{"costObject":"co","policy":"pol"}}`), &got); err != nil {
		t.Fatal(err)
	}
	if got.Budget == nil || *got.Budget.CostObject != "co" || *got.Budget.Policy != "pol" {
		t.Fatalf("budget not decoded: %+v", got.Budget)
	}
	b, ok := roundTripKeys(t, got)["budget"].(map[string]any)
	if !ok || b["costObject"] != "co" || b["policy"] != "pol" {
		t.Fatalf("budget not encoded: %v", b)
	}
	if _, ok := roundTripKeys(t, Key{Key: "k"})["budget"]; ok {
		t.Error("budget must be omitted when unset")
	}
}
