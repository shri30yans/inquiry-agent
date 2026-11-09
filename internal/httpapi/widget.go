package httpapi

import (
	"embed"
	"net/http"
)

//go:embed widget/v1.js widget/v1.css
var widgetFiles embed.FS

func widgetAssets() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /public/widget/v1.js", serveWidgetAsset("widget/v1.js", "text/javascript; charset=utf-8"))
	mux.HandleFunc("GET /public/widget/v1.css", serveWidgetAsset("widget/v1.css", "text/css; charset=utf-8"))
	return mux
}

func serveWidgetAsset(name, contentType string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		asset, err := widgetFiles.ReadFile(name)
		if err != nil {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", contentType)
		w.Header().Set("Cache-Control", "public, max-age=300")
		w.Header().Set("Access-Control-Allow-Origin", "*")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		_, _ = w.Write(asset)
	}
}
