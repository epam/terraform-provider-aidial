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

func TestGetRouterSuccess(t *testing.T) {
	var gotPath, gotKey string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.EscapedPath()
		gotKey = r.Header.Get("Api-Key")
		for _, h := range []string{"If-Match", "If-None-Match"} {
			if r.Header.Get(h) != "" {
				t.Errorf("unexpected %s header", h)
			}
		}
		w.Write([]byte(`{"name":"r","displayName":"R","maxRetryAttempts":1,"endpoint":null,
			"mode":"decision","decision":{"body":true,"timeoutMs":500,"maxDecisions":3},
			"interfaces":{"chat_completions":{"base_url":"http://x"}}}`))
	}))
	defer srv.Close()

	got, err := testClient(t, srv).GetRouter(context.Background(), "platform", "r")
	if err != nil {
		t.Fatalf("GetRouter: %v", err)
	}
	if got == nil || got.DisplayName == nil || *got.DisplayName != "R" || got.MaxRetryAttempts == nil || *got.MaxRetryAttempts != 1 {
		t.Fatalf("camelCase scalars not decoded: %+v", got)
	}
	if got.Mode == nil || *got.Mode != "decision" || got.Decision == nil || !*got.Decision.Body ||
		*got.Decision.MaxDecisions != 3 || *got.Decision.TimeoutMs != 500 {
		t.Fatalf("mode/decision not decoded: %+v", got)
	}
	if *got.Interfaces["chat_completions"].BaseURL != "http://x" {
		t.Fatalf("interfaces not decoded: %+v", got.Interfaces)
	}
	if gotPath != "/v1/routers/platform/r" || gotKey != "test-api-key" {
		t.Fatalf("unexpected request path %q or key %q", gotPath, gotKey)
	}
}

func TestGetRouterNotFound(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(404) }))
	defer srv.Close()
	got, err := testClient(t, srv).GetRouter(context.Background(), "platform", "r")
	if err != nil || got != nil {
		t.Fatalf("expected nil, nil; got %+v, %v", got, err)
	}
}

func TestSaveRouterCamelCaseBody(t *testing.T) {
	var body map[string]any
	var method, gotPath string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		method, gotPath = r.Method, r.URL.EscapedPath()
		raw, _ := io.ReadAll(r.Body)
		if err := json.Unmarshal(raw, &body); err != nil {
			t.Errorf("bad body: %v", err)
		}
		for _, h := range []string{"If-Match", "If-None-Match"} {
			if r.Header.Get(h) != "" {
				t.Errorf("unexpected %s header", h)
			}
		}
		w.Write([]byte(`{"name":"x"}`))
	}))
	defer srv.Close()

	mode, display, schemaID := "decision", "Router", "https://s/x"
	yes, three, ms := true, int64(3), int64(500)
	router := &Router{
		DisplayName:             &display,
		ApplicationTypeSchemaID: &schemaID,
		ApplicationProperties:   json.RawMessage(`{"a":1}`),
		Mode:                    &mode,
		Decision:                &RouterDecision{Body: &yes, MaxDecisions: &three, TimeoutMs: &ms},
	}
	if err := testClient(t, srv).SaveRouter(context.Background(), "platform", "r", router); err != nil {
		t.Fatalf("SaveRouter: %v", err)
	}
	if method != http.MethodPut || gotPath != "/v1/routers/platform/r" {
		t.Fatalf("unexpected request %s %s", method, gotPath)
	}
	for _, key := range []string{"displayName", "applicationTypeSchemaId", "applicationProperties", "mode", "decision"} {
		if _, ok := body[key]; !ok {
			t.Errorf("body misses %q: %v", key, body)
		}
	}
	decision := body["decision"].(map[string]any)
	if decision["body"] != true || decision["maxDecisions"] != float64(3) || decision["timeoutMs"] != float64(500) {
		t.Errorf("unexpected decision: %v", decision)
	}
	for _, key := range []string{"endpoint", "mcp", "routes", "external_services", "display_name"} {
		if _, ok := body[key]; ok {
			t.Errorf("body must not contain %q", key)
		}
	}
}

func TestSaveRouterSendsOnlySetFields(t *testing.T) {
	var body map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(raw, &body)
		w.Write([]byte(`{"name":"x"}`))
	}))
	defer srv.Close()
	mode := "proxy"
	if err := testClient(t, srv).SaveRouter(context.Background(), "platform", "r", &Router{Mode: &mode}); err != nil {
		t.Fatal(err)
	}
	if len(body) != 1 || body["mode"] != "proxy" {
		t.Fatalf("expected only mode, got %v", body)
	}
}

func TestRouterPathEncodedAsOneSegment(t *testing.T) {
	var gotPath string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.EscapedPath()
		w.Write([]byte(`{"name":"x"}`))
	}))
	defer srv.Close()
	if _, err := testClient(t, srv).GetRouter(context.Background(), "platform", "a b/c"); err != nil {
		t.Fatal(err)
	}
	if want := "/v1/routers/platform/a%20b%2Fc"; gotPath != want {
		t.Fatalf("expected %q, got %q", want, gotPath)
	}
}

func TestDeleteRouterIdempotent(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(404) }))
	defer srv.Close()
	if err := testClient(t, srv).DeleteRouter(context.Background(), "platform", "r"); err != nil {
		t.Fatalf("expected success on 404, got %v", err)
	}
}

func TestRouterAPIError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(422)
		w.Write([]byte("bad router"))
	}))
	defer srv.Close()
	err := testClient(t, srv).SaveRouter(context.Background(), "platform", "r", &Router{})
	if err == nil || !strings.Contains(err.Error(), "422") || !strings.Contains(err.Error(), "bad router") {
		t.Fatalf("expected status and body in error, got %v", err)
	}
}

func TestFileRouter(t *testing.T) {
	var gotPath string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.EscapedPath()
		if strings.HasSuffix(gotPath, "missing") {
			w.WriteHeader(404)
			return
		}
		w.Write([]byte(`{"name":"a/b"}`))
	}))
	defer srv.Close()
	c := testClient(t, srv)
	if _, err := c.GetFileRouter(context.Background(), "a/b"); err != nil {
		t.Fatal(err)
	}
	if want := "/v1/admin/config/file/routers/a%2Fb"; gotPath != want {
		t.Fatalf("expected %q, got %q", want, gotPath)
	}
	if got, err := c.GetFileRouter(context.Background(), "missing"); err != nil || got != nil {
		t.Fatalf("expected nil, nil; got %+v, %v", got, err)
	}
}
