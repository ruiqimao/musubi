package komga

import (
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/ruiqimao/musubi/minimal-server/internal/source"
)

type handlerTransport struct{ h http.Handler }

func (t handlerTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	rec := httptest.NewRecorder()
	t.h.ServeHTTP(rec, r)
	resp := rec.Result()
	resp.Request = r
	return resp, nil
}

func newTestClient(t *testing.T, h http.HandlerFunc) *Client {
	t.Helper()
	c, err := New(Config{
		BaseURL:    "https://komga.example.com",
		APIKey:     "test-key",
		HTTPClient: &http.Client{Transport: handlerTransport{h: h}},
	})
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func TestListPagesAndFetchImage(t *testing.T) {
	c := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/v1/books/b1/pages":
			w.Write([]byte(`[{"number":1},{"number":2}]`))
		case "/api/v1/books/b1/pages/1":
			w.Header().Set("Content-Type", "image/jpeg")
			w.Write([]byte("jpg-bytes"))
		default:
			http.NotFound(w, r)
		}
	})

	pages, err := c.ListPages(t.Context(), "b1")
	if err != nil {
		t.Fatal(err)
	}
	if len(pages) != 2 || pages[0].GetImage().GetPath() != "/api/v1/books/b1/pages/1" {
		t.Fatalf("pages = %+v", pages)
	}

	img, err := c.FetchImage(t.Context(), pages[0].GetImage().GetPath())
	if err != nil {
		t.Fatal(err)
	}
	defer img.Body.Close()
	raw, _ := io.ReadAll(img.Body)
	if img.ContentType != "image/jpeg" || string(raw) != "jpg-bytes" {
		t.Fatalf("img = (%q, %q)", img.ContentType, raw)
	}

	if _, err := c.ListPages(t.Context(), "missing"); !errors.Is(err, source.ErrNotFound) {
		t.Fatalf("missing err = %v, want ErrNotFound", err)
	}
}
