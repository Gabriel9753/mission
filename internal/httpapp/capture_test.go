package httpapp

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"testing/fstest"
)

func TestShareTargetKeepsTextInDraft(t *testing.T) {
	shell := fstest.MapFS{"index.html": {Data: []byte("<html><body><div id=\"app\"></div></body></html>")}}
	form := url.Values{"text": {"Ein Gedanke </script> & ein Link"}, "url": {"https://example.org/?a=1&b=2"}}
	r := httptest.NewRequest(http.MethodPost, "/teilen", strings.NewReader(form.Encode()))
	r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	w := httptest.NewRecorder()

	serveShareTarget(shell)(w, r)

	body := w.Body.String()
	if w.Code != http.StatusOK || w.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("expected an uncached draft, got %d and %v", w.Code, w.Header())
	}
	if !strings.Contains(body, `id="mission-share">{"text":"Ein Gedanke \u003c/script\u003e \u0026 ein Link"`) ||
		strings.Count(body, "</script>") != 1 {
		t.Fatalf("expected escaped text in a single JSON script element, got %s", body)
	}
}

func TestQuickCaptureRejectsDifferentOwner(t *testing.T) {
	r := httptest.NewRequest(http.MethodPost, "/api/v1/capture", strings.NewReader(`{"owner":"other","kind":"idea","body":"Text"}`))
	w := httptest.NewRecorder()

	quickCapture(planRequest{w: w, r: r, captureKey: "expected"})

	if w.Code != http.StatusForbidden {
		t.Fatalf("expected 403 for a capture from another account, got %d", w.Code)
	}
}
