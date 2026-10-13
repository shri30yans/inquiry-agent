// Package web serves the compiled browser frontend (apps/web/dist): the public
// site at "/" and the single-page application under "/app/". It owns no
// business logic; the application talks to the tenant API under /api.
package web

import (
	"errors"
	"io/fs"
	"net/http"
	"path"
	"strings"
)

const (
	appPrefix = "/app/"
	appShell  = "app/index.html"
	// assetsPrefix holds Vite's content-hashed build output, which never
	// changes for a given URL and can be cached indefinitely.
	assetsPrefix = "/assets/"
)

// Handler serves files from dist. Requests under /app/ that do not name a
// file are client-side routes and receive the application shell. Directory
// listings are never produced.
func Handler(dist fs.FS) http.Handler {
	files := http.FileServerFS(dist)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			w.Header().Set("Allow", "GET, HEAD")
			http.Error(w, http.StatusText(http.StatusMethodNotAllowed), http.StatusMethodNotAllowed)
			return
		}
		if r.URL.Path == "/app" {
			http.Redirect(w, r, appPrefix, http.StatusMovedPermanently)
			return
		}

		name := strings.TrimPrefix(path.Clean(r.URL.Path), "/")
		switch {
		case isFile(dist, name):
			setCacheHeaders(w, r.URL.Path)
			files.ServeHTTP(w, r)
		case name == "" || isFile(dist, path.Join(name, "index.html")):
			w.Header().Set("Cache-Control", "no-cache")
			files.ServeHTTP(w, r)
		case strings.HasPrefix(r.URL.Path, appPrefix) && path.Ext(name) == "":
			w.Header().Set("Cache-Control", "no-cache")
			http.ServeFileFS(w, r, dist, appShell)
		default:
			http.NotFound(w, r)
		}
	})
}

// isFile reports whether name is a regular file in fsys.
func isFile(fsys fs.FS, name string) bool {
	if name == "" {
		return false
	}
	info, err := fs.Stat(fsys, name)
	if err != nil {
		return false
	}
	return info.Mode().IsRegular()
}

func setCacheHeaders(w http.ResponseWriter, urlPath string) {
	if strings.HasPrefix(urlPath, assetsPrefix) {
		w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
		return
	}
	w.Header().Set("Cache-Control", "no-cache")
}

// ErrMissingBuild reports that the frontend has not been compiled.
var ErrMissingBuild = errors.New("web: frontend build not found; run `make web-build`")

// CheckBuild reports ErrMissingBuild when dist lacks the site or application
// entry points, so a misconfigured deployment fails at startup rather than
// serving 404s.
func CheckBuild(dist fs.FS) error {
	for _, entry := range []string{"index.html", appShell} {
		if !isFile(dist, entry) {
			return ErrMissingBuild
		}
	}
	return nil
}
