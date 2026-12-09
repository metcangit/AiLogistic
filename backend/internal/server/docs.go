package server

import (
	"bytes"
	_ "embed"
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/swaggest/swgui"
	"github.com/swaggest/swgui/v5emb"
)

//go:embed openapi.json
var openAPISpec []byte

func registerAPIDocs(r chi.Router) {
	ui := v5emb.NewHandlerWithConfig(swgui.Config{
		Title:       "Logistics API",
		SwaggerJSON: "/openapi.json",
		BasePath:    "/docs/",
		SettingsUI: map[string]string{
			"defaultModelsExpandDepth": "0",
			"persistAuthorization":     "false",
			"withCredentials":          "true",
		},
	})
	r.Get("/docs", ui.ServeHTTP)
	r.Get("/docs/*", ui.ServeHTTP)
	r.Get("/openapi.json", func(w http.ResponseWriter, req *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		http.ServeContent(w, req, "openapi.json", time.Time{}, bytes.NewReader(openAPISpec))
	})
}
