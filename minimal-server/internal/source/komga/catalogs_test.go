package komga

import (
	"net/http"
	"testing"
)

func TestListCatalogs(t *testing.T) {
	c := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/v1/libraries":
			w.Write([]byte(`[{"id":"lib-1","name":"Manga"}]`))
		case "/api/v1/collections":
			if r.URL.Query().Get("library_id") != "lib-1" || r.URL.Query().Get("unpaged") != "true" {
				t.Errorf("unexpected collections query: %s", r.URL.RawQuery)
			}
			w.Write([]byte(`{"content":[{"id":"col-1","name":"Favorites"}],"last":true}`))
		default:
			http.NotFound(w, r)
		}
	})

	cats, err := c.ListCatalogs(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if len(cats) != 1 || cats[0].GetId() != "lib-1" || cats[0].GetTitle() != "Manga" {
		t.Fatalf("cats = %+v", cats)
	}
	listings := cats[0].GetListings()
	if len(listings) != 1 || listings[0].GetId() != "collection:col-1" || listings[0].GetTitle() != "Favorites" {
		t.Fatalf("listings = %+v", listings)
	}
}
