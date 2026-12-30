package main

import (
	"log"
	"mime"
	"net/http"
	"os"
	"path/filepath"
	"strings"

	kit "ihub-plugin-zdic/kit"
)

func pluginDir() string {
	if d := strings.TrimSpace(os.Getenv("IHUB_PLUGIN_DIR")); d != "" {
		return d
	}
	return "."
}

func mimeForExt(path string) string {
	switch strings.ToLower(filepath.Ext(path)) {
	case ".html", ".htm":
		return "text/html; charset=utf-8"
	case ".css":
		return "text/css; charset=utf-8"
	case ".js", ".mjs":
		return "text/javascript; charset=utf-8"
	case ".json":
		return "application/json; charset=utf-8"
	case ".svg":
		return "image/svg+xml"
	}
	if t := mime.TypeByExtension(filepath.Ext(path)); t != "" {
		return t
	}
	return "application/octet-stream"
}

func serveAsset(w http.ResponseWriter, r *http.Request) {
	name := r.PathValue("name")
	root, err := filepath.Abs(filepath.Join(pluginDir(), "panel"))
	if err != nil {
		kit.WriteJSON(w, http.StatusInternalServerError, map[string]any{"ok": false, "error": "panel dir unavailable"})
		return
	}
	target := filepath.Join(root, filepath.FromSlash(name))
	rel, err := filepath.Rel(root, target)
	if err != nil || rel == "." || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) || filepath.IsAbs(rel) {
		kit.WriteJSON(w, http.StatusForbidden, map[string]any{"ok": false, "error": "forbidden"})
		return
	}
	data, err := os.ReadFile(target)
	if err != nil {
		if os.IsNotExist(err) {
			kit.WriteJSON(w, http.StatusNotFound, map[string]any{"ok": false, "error": "not found"})
		} else {
			kit.WriteJSON(w, http.StatusInternalServerError, map[string]any{"ok": false, "error": err.Error()})
		}
		return
	}
	w.Header().Set("Content-Type", mimeForExt(target))
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(data)
}

func newHandler(client *zdicClient) http.Handler {
	mux := http.NewServeMux()

	mux.HandleFunc("GET /api/settings", func(w http.ResponseWriter, r *http.Request) {
		kit.WriteJSON(w, http.StatusOK, map[string]any{
			"ok":       true,
			"settings": map[string]any{"ui_language": kit.ConfiguredLocale()},
		})
	})

	mux.HandleFunc("GET /api/zdic", func(w http.ResponseWriter, r *http.Request) {
		locale := kit.Locale(r)
		q := r.URL.Query().Get("q")
		tradRaw := strings.ToLower(strings.TrimSpace(r.URL.Query().Get("traditional")))
		traditional := tradRaw == "true" || tradRaw == "1" || tradRaw == "yes" || tradRaw == "on"
		res, zerr := client.lookup(q, traditional, false, locale)
		if zerr != nil {
			kit.WriteJSON(w, http.StatusBadRequest, map[string]any{
				"ok":    false,
				"error": zerr.Msg,
				"hint":  tr(locale, "err.hint.network", nil),
			})
			return
		}
		kit.WriteJSON(w, http.StatusOK, map[string]any{"ok": true, "result": res, "text": zdicResultText(res, locale)})
	})

	mux.HandleFunc("GET /api/zdic/assets/{name...}", serveAsset)

	return mux
}

func main() {
	client := newZdicClient(defaultBaseURL)
	if err := kit.Run("zdic", newHandler(client)); err != nil {
		log.Fatal(err)
	}
}
