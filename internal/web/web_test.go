package web

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/fstest"
)

func testBuild() fstest.MapFS {
	return fstest.MapFS{
		"index.html":           {Data: []byte("landing page")},
		"app/index.html":       {Data: []byte("application shell")},
		"assets/app-abc123.js": {Data: []byte("console.log(1)")},
		"favicon.svg":          {Data: []byte("<svg/>")},
	}
}

func TestHandler(t *testing.T) {
	handler := Handler(testBuild())

	tests := []struct {
		name      string
		method    string
		target    string
		status    int
		body      string
		location  string
		cacheCtrl string
	}{
		{name: "landing page", target: "/", status: http.StatusOK, body: "landing page", cacheCtrl: "no-cache"},
		{name: "application root", target: "/app/", status: http.StatusOK, body: "application shell", cacheCtrl: "no-cache"},
		{name: "application canonical path", target: "/app", status: http.StatusMovedPermanently, location: "/app/"},
		{name: "client route gets shell", target: "/app/0b6c/inbox/42", status: http.StatusOK, body: "application shell", cacheCtrl: "no-cache"},
		{name: "hashed asset is immutable", target: "/assets/app-abc123.js", status: http.StatusOK, body: "console.log(1)", cacheCtrl: "public, max-age=31536000, immutable"},
		{name: "unhashed file revalidates", target: "/favicon.svg", status: http.StatusOK, cacheCtrl: "no-cache"},
		{name: "missing application file is not masked", target: "/app/missing.js", status: http.StatusNotFound},
		{name: "missing site page", target: "/pricing", status: http.StatusNotFound},
		{name: "directory is not listed", target: "/assets/", status: http.StatusNotFound},
		{name: "head is allowed", method: http.MethodHead, target: "/", status: http.StatusOK},
		{name: "writes are rejected", method: http.MethodPost, target: "/", status: http.StatusMethodNotAllowed},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			method := tc.method
			if method == "" {
				method = http.MethodGet
			}
			rec := httptest.NewRecorder()
			handler.ServeHTTP(rec, httptest.NewRequest(method, tc.target, nil))

			if rec.Code != tc.status {
				t.Fatalf("status = %d, want %d", rec.Code, tc.status)
			}
			if tc.body != "" && !strings.Contains(rec.Body.String(), tc.body) {
				t.Errorf("body = %q, want it to contain %q", rec.Body.String(), tc.body)
			}
			if got := rec.Header().Get("Location"); tc.location != "" && got != tc.location {
				t.Errorf("Location = %q, want %q", got, tc.location)
			}
			if got := rec.Header().Get("Cache-Control"); tc.cacheCtrl != "" && got != tc.cacheCtrl {
				t.Errorf("Cache-Control = %q, want %q", got, tc.cacheCtrl)
			}
		})
	}
}

func TestCheckBuild(t *testing.T) {
	if err := CheckBuild(testBuild()); err != nil {
		t.Fatalf("CheckBuild(complete build) = %v, want nil", err)
	}
	incomplete := fstest.MapFS{"index.html": {Data: []byte("landing page")}}
	if err := CheckBuild(incomplete); !errors.Is(err, ErrMissingBuild) {
		t.Fatalf("CheckBuild(incomplete build) = %v, want ErrMissingBuild", err)
	}
}
