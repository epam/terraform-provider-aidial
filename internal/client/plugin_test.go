package client

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
)

func TestGetPluginDecodesAndIgnoresMetadata(t *testing.T) {
	var gotMethod, gotPath, gotKey string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotMethod, gotPath, gotKey = r.Method, r.URL.EscapedPath(), r.Header.Get("Api-Key")
		for _, h := range []string{"If-Match", "If-None-Match"} {
			if r.Header.Get(h) != "" {
				t.Errorf("unexpected %s header", h)
			}
		}
		_, _ = w.Write([]byte(`{"pluginId":"forward","settings":{"deployment":"gpt","n":1,"nested":{"a":[1,2]}},"name":"p","status":"valid"}`))
	}))
	got, err := testClient(t, srv).GetPlugin(context.Background(), "platform", "p:1")
	if err != nil {
		t.Fatalf("GetPlugin: %v", err)
	}
	if gotMethod != http.MethodGet || gotPath != "/v1/plugins/platform/p:1" || gotKey != "test-api-key" {
		t.Fatalf("unexpected request %s %q with key %q", gotMethod, gotPath, gotKey)
	}
	if got.PluginID != "forward" || string(got.Settings) != `{"deployment":"gpt","n":1,"nested":{"a":[1,2]}}` {
		t.Fatalf("not decoded: %+v (settings %s)", got, got.Settings)
	}
}

func TestGetPluginKeepsEmptySettings(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`{"pluginId":"forward","settings":{},"name":"p","status":"valid"}`))
	}))
	got, err := testClient(t, srv).GetPlugin(context.Background(), "platform", "p")
	if err != nil || got == nil {
		t.Fatalf("GetPlugin: %+v, %v", got, err)
	}
	if string(got.Settings) != `{}` {
		t.Fatalf("settings = %q, want {}", got.Settings)
	}
}

func TestPluginPathIsOneEscapedSegment(t *testing.T) {
	var gotPath string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.EscapedPath()
		w.WriteHeader(http.StatusNotFound)
	}))
	got, err := testClient(t, srv).GetPlugin(context.Background(), "platform", "a/b c")
	if err != nil || got != nil {
		t.Fatalf("404 must give nil, nil, got %+v, %v", got, err)
	}
	if gotPath != "/v1/plugins/platform/a%2Fb%20c" {
		t.Fatalf("path not escaped as one segment: %q", gotPath)
	}
}

func TestSavePluginSendsPluginIDAndNoNameOrType(t *testing.T) {
	var method, path, body string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		method, path = r.Method, r.URL.EscapedPath()
		b, _ := io.ReadAll(r.Body)
		body = string(b)
		_, _ = w.Write([]byte(`{"name":"p"}`))
	}))
	plugin := &Plugin{PluginID: "forward", Settings: json.RawMessage(`{"deployment":"gpt"}`)}
	if err := testClient(t, srv).SavePlugin(context.Background(), "platform", "p", plugin); err != nil {
		t.Fatalf("SavePlugin: %v", err)
	}
	if method != http.MethodPut || path != "/v1/plugins/platform/p" || body != `{"pluginId":"forward","settings":{"deployment":"gpt"}}` {
		t.Fatalf("unexpected request %s %s %s", method, path, body)
	}
	for _, forbidden := range []string{`"name"`, `"type"`} {
		if strings.Contains(body, forbidden) {
			t.Errorf("body must not carry %s: %s", forbidden, body)
		}
	}
}

func TestSavePluginSettingsOmittedWhenUnsetAndSentWhenEmpty(t *testing.T) {
	var body string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		body = string(b)
		_, _ = w.Write([]byte(`{"name":"p"}`))
	}))
	c := testClient(t, srv)
	if err := c.SavePlugin(context.Background(), "platform", "p", &Plugin{PluginID: "forward"}); err != nil {
		t.Fatalf("SavePlugin: %v", err)
	}
	if body != `{"pluginId":"forward"}` {
		t.Fatalf("unset settings must be omitted, got %s", body)
	}
	if err := c.SavePlugin(context.Background(), "platform", "p", &Plugin{PluginID: "forward", Settings: json.RawMessage(`{}`)}); err != nil {
		t.Fatalf("SavePlugin: %v", err)
	}
	if body != `{"pluginId":"forward","settings":{}}` {
		t.Fatalf("empty settings must be sent, got %s", body)
	}
}

func TestSavePluginErrorsCarryStatusAndBody(t *testing.T) {
	for status, body := range map[int]string{
		http.StatusBadRequest:          `Failed to parse Plugin: Cannot construct instance of Plugin, problem: Plugin pluginId cannot be null or blank`,
		http.StatusUnprocessableEntity: `{"validationWarnings":[{"field":"pluginId","message":"Plugin 'p': No plugin provider of id 'x' is loaded"}]}`,
	} {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(status)
			_, _ = w.Write([]byte(body))
		}))
		err := testClient(t, srv).SavePlugin(context.Background(), "platform", "p", &Plugin{PluginID: "x"})
		if err == nil || !strings.Contains(err.Error(), strconv.Itoa(status)) || !strings.Contains(err.Error(), body) {
			t.Errorf("status %d: error must include status and body, got %v", status, err)
		}
	}
}

func TestDeletePluginStatuses(t *testing.T) {
	for status, wantErr := range map[int]bool{http.StatusNoContent: false, http.StatusNotFound: false, http.StatusForbidden: true} {
		var method, path string
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			method, path = r.Method, r.URL.EscapedPath()
			w.WriteHeader(status)
			if status == http.StatusForbidden {
				_, _ = w.Write([]byte("Forbidden"))
			}
		}))
		err := testClient(t, srv).DeletePlugin(context.Background(), "platform", "p")
		if (err != nil) != wantErr {
			t.Errorf("status %d: err = %v, want error %v", status, err, wantErr)
		}
		if method != http.MethodDelete || path != "/v1/plugins/platform/p" {
			t.Errorf("status %d: unexpected request %s %s", status, method, path)
		}
		if wantErr && (!strings.Contains(err.Error(), "403") || !strings.Contains(err.Error(), "Forbidden")) {
			t.Errorf("error must include status and body: %v", err)
		}
	}
}

func TestGetFilePluginUsesAdminPathAndIgnoresMetadata(t *testing.T) {
	var gotMethod, gotPath, gotKey string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotMethod, gotPath, gotKey = r.Method, r.URL.EscapedPath(), r.Header.Get("Api-Key")
		_, _ = w.Write([]byte(`{"pluginId":"forward","settings":{"deployment":"gpt"},"name":"static","status":"valid"}`))
	}))
	got, err := testClient(t, srv).GetFilePlugin(context.Background(), "static")
	if err != nil {
		t.Fatalf("GetFilePlugin: %v", err)
	}
	if gotMethod != http.MethodGet || gotPath != "/v1/admin/config/file/plugins/static" || gotKey != "test-api-key" {
		t.Fatalf("unexpected request %s %q with key %q", gotMethod, gotPath, gotKey)
	}
	if got.PluginID != "forward" || string(got.Settings) != `{"deployment":"gpt"}` {
		t.Fatalf("not decoded: %+v", got)
	}
}

func TestGetFilePluginNotFoundAndEscaping(t *testing.T) {
	var gotPath string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.EscapedPath()
		w.WriteHeader(http.StatusNotFound)
	}))
	got, err := testClient(t, srv).GetFilePlugin(context.Background(), "a/b c")
	if err != nil || got != nil {
		t.Fatalf("404 must give nil, nil, got %+v, %v", got, err)
	}
	if gotPath != "/v1/admin/config/file/plugins/a%2Fb%20c" {
		t.Fatalf("name not escaped as one segment: %q", gotPath)
	}
}
