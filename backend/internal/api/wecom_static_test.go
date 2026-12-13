package api

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	embedded "github.com/brf-tech/filex/backend/embed"
	"github.com/go-chi/chi/v5"
)

func TestWecomStaticEntry(t *testing.T) {
	r := chi.NewRouter()
	wireStatic(r, embedded.FS, "", nil)
	_, err := embedded.FS.ReadFile("admin/index.html")
	if err != nil {
		t.Fatal("build and sync the frontend before running static entry tests:", err)
	}
	canonical := httptest.NewRecorder()
	r.ServeHTTP(canonical, httptest.NewRequest(http.MethodGet, "/drive/home", nil))
	index := canonical.Body.String()
	for _, path := range []string{"/wecom/", "/wecom/home", "/wecom/login", "/wecom/explore?storage=Files", "/wecom/files/edit?path=Files%3A%2F%2Fhello.txt", "/drive/home", "/admin/login"} {
		t.Run(path, func(t *testing.T) {
			w := httptest.NewRecorder()
			r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, path, nil))
			if w.Code != http.StatusOK || w.Body.String() != string(index) {
				t.Fatalf("SPA deep link: status %d, index match %v", w.Code, w.Body.String() == string(index))
			}
			if !strings.Contains(w.Header().Get("Content-Type"), "text/html") {
				t.Fatal("SPA response is not HTML")
			}
		})
	}
	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/wecom", nil))
	if w.Code != http.StatusMovedPermanently || w.Header().Get("Location") != "/wecom/" {
		t.Fatalf("bare entry: %d %s", w.Code, w.Header().Get("Location"))
	}
	w = httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/wecom/assets/missing.js", nil))
	if w.Code != http.StatusNotFound {
		t.Fatalf("missing asset must not serve the SPA: %d", w.Code)
	}
}
