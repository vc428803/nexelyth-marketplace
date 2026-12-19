package app

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
)

func TestMarketplaceWebArtworkCache(t *testing.T) {
	root := t.TempDir()
	for _, name := range []string{"index.html", "nexelyth/banner.webp", "nexelyth/original.png", "outside.webp"} {
		path := filepath.Join(root, name)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte("fixture"), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	handler, err := MarketplaceWeb(root, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "private, no-cache")
		w.WriteHeader(http.StatusUnauthorized)
	}))
	if err != nil {
		t.Fatal(err)
	}

	for _, tc := range []struct {
		path  string
		state int
		cache string
	}{
		{"/nexelyth/banner.webp", http.StatusOK, "public, max-age=3600"},
		{"/nexelyth/original.png", http.StatusOK, ""},
		{"/outside.webp", http.StatusOK, ""},
		{"/nexelyth/missing.webp", http.StatusNotFound, ""},
		{"/MemberRegisterPage/login", http.StatusOK, "no-cache"},
		{"/marketplace-api/api/inventory/me", http.StatusUnauthorized, "private, no-cache"},
	} {
		t.Run(tc.path, func(t *testing.T) {
			request := httptest.NewRequest(http.MethodGet, tc.path, nil)
			request.Header.Set("Accept", "text/html")
			response := httptest.NewRecorder()
			handler.ServeHTTP(response, request)
			if cache := response.Header().Get("Cache-Control"); response.Code != tc.state || cache != tc.cache {
				t.Fatalf("got status %d and cache %q; want %d and %q", response.Code, cache, tc.state, tc.cache)
			}
		})
	}
}
