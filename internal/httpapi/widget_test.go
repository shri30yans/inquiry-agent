package httpapi

import (
	"net/http/httptest"
	"strings"
	"testing"
)

func TestWidgetAssetsArePublicVersionedResources(t *testing.T) {
	handler := (&Server{}).Handler()
	for _, test := range []struct {
		path        string
		contentType string
		contains    string
	}{
		{path: "/public/widget/v1.js", contentType: "text/javascript; charset=utf-8", contains: "secondary_color"},
		{path: "/public/widget/v1.css", contentType: "text/css; charset=utf-8", contains: "--iw-secondary"},
	} {
		t.Run(test.path, func(t *testing.T) {
			request := httptest.NewRequest("GET", test.path, nil)
			response := httptest.NewRecorder()
			handler.ServeHTTP(response, request)
			if response.Code != 200 {
				t.Fatalf("status = %d, want 200", response.Code)
			}
			if got := response.Header().Get("Content-Type"); got != test.contentType {
				t.Fatalf("Content-Type = %q, want %q", got, test.contentType)
			}
			if response.Header().Get("Access-Control-Allow-Origin") != "*" {
				t.Fatal("public embed asset missing cross-origin header")
			}
			if !strings.Contains(response.Body.String(), test.contains) {
				t.Fatalf("asset does not contain %q", test.contains)
			}
		})
	}
}
