package mobileweb

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestHandlerServesEmbeddedClient(t *testing.T) {
	handler := Handler()
	cases := []struct {
		path        string
		contentType string
		body        string
	}{
		{"/", "text/html", "Agent Harness"},
		{"/styles.css", "text/css", "--bg"},
		{"/app.js", "javascript", "AHBack"},
		{"/chat.js", "javascript", "streamChat"},
	}
	for _, tc := range cases {
		req := httptest.NewRequest(http.MethodGet, tc.path, nil)
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("GET %s status = %d, want 200", tc.path, rec.Code)
		}
		if ct := rec.Header().Get("Content-Type"); !strings.Contains(ct, tc.contentType) {
			t.Errorf("GET %s Content-Type = %q, want to contain %q", tc.path, ct, tc.contentType)
		}
		if !strings.Contains(rec.Body.String(), tc.body) {
			t.Errorf("GET %s body missing %q", tc.path, tc.body)
		}
	}
}

func TestHandlerRejectsMissingAsset(t *testing.T) {
	req := httptest.NewRequest(http.MethodGet, "/missing-asset.js", nil)
	rec := httptest.NewRecorder()
	Handler().ServeHTTP(rec, req)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("GET missing asset status = %d, want 404", rec.Code)
	}
}
