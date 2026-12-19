package app

import (
	"fmt"
	"io/fs"
	"net/http"
	"os"
	"path"
	"strings"
)

const marketplaceAPIPrefix = "/marketplace-api"

// MarketplaceWeb serves the Vite build and Go API from a shared origin.
func MarketplaceWeb(directory string, api http.Handler) (http.Handler, error) {
	root := os.DirFS(directory)
	index, err := fs.Stat(root, "index.html")
	if err != nil {
		return nil, fmt.Errorf("open marketplace web build: %w", err)
	}
	if !index.Mode().IsRegular() {
		return nil, fmt.Errorf("marketplace web index.html is not a regular file")
	}

	files := http.FileServer(http.FS(root))
	api = http.StripPrefix(marketplaceAPIPrefix, api)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.URL.Path, marketplaceAPIPrefix+"/") {
			api.ServeHTTP(w, r)
			return
		}
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			http.NotFound(w, r)
			return
		}
		name := strings.TrimPrefix(path.Clean(r.URL.Path), "/")
		if name != "" {
			if info, err := fs.Stat(root, name); err == nil && info.Mode().IsRegular() {
				if strings.HasPrefix(name, "nexelyth/") && path.Ext(name) == ".webp" {
					w.Header().Set("Cache-Control", "public, max-age=3600")
				}
				files.ServeHTTP(w, r)
				return
			}
			if path.Ext(name) != "" || !strings.Contains(r.Header.Get("Accept"), "text/html") {
				http.NotFound(w, r)
				return
			}
		}
		w.Header().Set("Cache-Control", "no-cache")
		http.ServeFileFS(w, r, root, "index.html")
	}), nil
}
