package client

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestGetGlobalSettings(t *testing.T) {
	var gotPath, gotKey string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath, gotKey = r.URL.EscapedPath(), r.Header.Get("Api-Key")
		for _, h := range []string{"If-Match", "If-None-Match"} {
			if r.Header.Get(h) != "" {
				t.Errorf("unexpected %s header", h)
			}
		}
		w.Write([]byte(`{"globalInterceptors":["a"],"retriableErrorCodes":[502,503],
			"rateLimitSchedule":{"resetTime":"00:00","timezone":"UTC","weekStartDay":"Mon"},
			"spendingLimits":{"mode":"shadow","budgetMandatory":true},
			"analytics":{"securedSubject":[{"function":"EQUAL","source":"s","targets":["t"]}]}}`))
	}))
	got, err := testClient(t, srv).GetGlobalSettings(context.Background(), "platform")
	if err != nil {
		t.Fatalf("GetGlobalSettings: %v", err)
	}
	if gotPath != "/v1/settings/platform/global" || gotKey != "test-api-key" {
		t.Fatalf("unexpected path %q or key %q", gotPath, gotKey)
	}
	if (*got.GlobalInterceptors)[0] != "a" || (*got.RetriableErrorCodes)[1] != 503 ||
		*got.RateLimitSchedule.WeekStartDay != "Mon" || *got.SpendingLimits.Mode != "shadow" || !*got.SpendingLimits.BudgetMandatory ||
		*(*got.Analytics.SecuredSubject)[0].Function != "EQUAL" || (*(*got.Analytics.SecuredSubject)[0].Targets)[0] != "t" {
		t.Fatalf("camelCase fields not decoded: %+v", got)
	}
}

func TestGetGlobalSettingsNotFound(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(404) }))
	got, err := testClient(t, srv).GetGlobalSettings(context.Background(), "platform")
	if err != nil || got != nil {
		t.Fatalf("expected nil, nil; got %+v, %v", got, err)
	}
}

func TestSaveGlobalSettingsBody(t *testing.T) {
	var body map[string]any
	var method, gotPath string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		method, gotPath = r.Method, r.URL.EscapedPath()
		raw, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(raw, &body)
		w.Write([]byte(`{"name":"global"}`))
	}))
	empty := []string{}
	mode := "enforce"
	err := testClient(t, srv).SaveGlobalSettings(context.Background(), "platform", &GlobalSettings{
		GlobalInterceptors: &empty,
		SpendingLimits:     &SpendingLimits{Mode: &mode},
	})
	if err != nil {
		t.Fatalf("SaveGlobalSettings: %v", err)
	}
	if method != http.MethodPut || gotPath != "/v1/settings/platform/global" {
		t.Fatalf("unexpected request %s %s", method, gotPath)
	}
	if list, ok := body["globalInterceptors"].([]any); !ok || len(list) != 0 {
		t.Fatalf("an empty list must be sent as []: %v", body)
	}
	if _, set := body["retriableErrorCodes"]; set {
		t.Fatalf("unset fields must be omitted: %v", body)
	}
	if body["spendingLimits"].(map[string]any)["mode"] != "enforce" {
		t.Fatalf("spendingLimits.mode not sent: %v", body)
	}
}

func TestDeleteGlobalSettingsNotFoundIsSuccess(t *testing.T) {
	var method string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { method = r.Method; w.WriteHeader(404) }))
	if err := testClient(t, srv).DeleteGlobalSettings(context.Background(), "platform"); err != nil || method != http.MethodDelete {
		t.Fatalf("expected success on 404, got %v (method %s)", err, method)
	}
}

func TestGetFileGlobalSettings(t *testing.T) {
	var gotPath string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.EscapedPath()
		w.Write([]byte(`{"retriableErrorCodes":[500]}`))
	}))
	got, err := testClient(t, srv).GetFileGlobalSettings(context.Background())
	if err != nil || got == nil || (*got.RetriableErrorCodes)[0] != 500 {
		t.Fatalf("unexpected result %+v, %v", got, err)
	}
	if gotPath != "/v1/admin/config/file/settings/global" {
		t.Fatalf("unexpected path %q", gotPath)
	}
}
