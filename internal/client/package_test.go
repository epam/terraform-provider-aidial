package client

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestGetPackageDecodesAndOmitsNothingElse(t *testing.T) {
	var gotPath, gotKey string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath, gotKey = r.URL.EscapedPath(), r.Header.Get("Api-Key")
		for _, h := range []string{"If-Match", "If-None-Match"} {
			if r.Header.Get(h) != "" {
				t.Errorf("unexpected %s header", h)
			}
		}
		_, _ = w.Write([]byte(`{"deployments":["zeta","alpha","alpha"],"description":"d","name":"p","status":"valid"}`))
	}))
	got, err := testClient(t, srv).GetPackage(context.Background(), "platform", "p:1")
	if err != nil {
		t.Fatalf("GetPackage: %v", err)
	}
	if gotPath != "/v1/packages/platform/p:1" || gotKey != "test-api-key" {
		t.Fatalf("unexpected path %q or key %q", gotPath, gotKey)
	}
	if strings.Join(got.Deployments, ",") != "zeta,alpha,alpha" || got.Description == nil || *got.Description != "d" {
		t.Fatalf("not decoded in order: %+v", got)
	}
}

func TestPackagePathIsOneEscapedSegment(t *testing.T) {
	var gotPath string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.EscapedPath()
		w.WriteHeader(http.StatusNotFound)
	}))
	got, err := testClient(t, srv).GetPackage(context.Background(), "platform", "a/b c")
	if err != nil || got != nil {
		t.Fatalf("404 must give nil, nil, got %+v, %v", got, err)
	}
	if gotPath != "/v1/packages/platform/a%2Fb%20c" {
		t.Fatalf("path not escaped as one segment: %q", gotPath)
	}
}

func TestSavePackageSendsDeploymentsAndNoName(t *testing.T) {
	var method, body string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		method = r.Method
		b, _ := io.ReadAll(r.Body)
		body = string(b)
		_, _ = w.Write([]byte(`{"name":"p"}`))
	}))
	if err := testClient(t, srv).SavePackage(context.Background(), "platform", "p", &Package{Deployments: []string{"b", "a"}}); err != nil {
		t.Fatalf("SavePackage: %v", err)
	}
	if method != http.MethodPut || body != `{"deployments":["b","a"]}` {
		t.Fatalf("unexpected request %s %s", method, body)
	}
}

func TestDeletePackageStatuses(t *testing.T) {
	for status, wantErr := range map[int]bool{http.StatusNoContent: false, http.StatusNotFound: false, http.StatusConflict: true} {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(status)
			if status == http.StatusConflict {
				_, _ = w.Write([]byte("Package 'p' is referenced by 1 policy(ies)"))
			}
		}))
		err := testClient(t, srv).DeletePackage(context.Background(), "platform", "p")
		if (err != nil) != wantErr {
			t.Errorf("status %d: err = %v, want error %v", status, err, wantErr)
		}
		if wantErr && (!strings.Contains(err.Error(), "409") || !strings.Contains(err.Error(), "referenced by 1 policy")) {
			t.Errorf("409 error must include status and body: %v", err)
		}
	}
}
