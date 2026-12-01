package komga

import (
	"errors"
	"net/http"
	"testing"

	"github.com/ruiqimao/musubi/minimal-server/internal/source"
)

func TestGetCatalogFilters(t *testing.T) {
	c := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/v1/libraries/lib-1":
			w.Write([]byte(`{"id":"lib-1"}`))
		case "/api/v1/genres":
			w.Write([]byte(`["Action","Comedy"]`))
		case "/api/v1/tags":
			w.Write([]byte(`[]`))
		case "/api/v1/publishers":
			w.Write([]byte(`["Viz"]`))
		default:
			http.NotFound(w, r)
		}
	})

	groups, err := c.GetCatalogFilters(t.Context(), "lib-1")
	if err != nil {
		t.Fatal(err)
	}
	if len(groups) != 1 || len(groups[0].GetFilters()) != 4 {
		t.Fatalf("filters = %+v, want 1 group with 4 filters (tags omitted)", groups)
	}
	if _, err := c.GetCatalogFilters(t.Context(), "missing"); !errors.Is(err, source.ErrNotFound) {
		t.Fatalf("missing err = %v, want ErrNotFound", err)
	}
}
