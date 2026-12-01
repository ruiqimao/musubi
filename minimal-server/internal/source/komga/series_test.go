package komga

import (
	"fmt"
	"net/http"
	"slices"
	"testing"

	musubiv1 "github.com/ruiqimao/musubi/minimal-server/gen/musubi/v1"
)

func TestGetSeries(t *testing.T) {
	c := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/v1/series/s1":
			w.Write([]byte(`{
				"id":"s1","libraryId":"lib-1","name":"Fallback","lastModified":"2026-01-01",
				"metadata":{"status":"ENDED","title":"Berserk","publisher":"Dark Horse","genres":["Action"],"links":[{"url":"https://example.com"}]},
				"booksMetadata":{"summary":"Book summary","authors":[
					{"name":"Miura","role":"writer"},
					{"name":"Miura","role":"writer"},
					{"name":"Miura","role":"penciller"},
					{"name":"Miura","role":"inker"},
					{"name":"Carol","role":"letterer"},
					{"name":"Eve","role":"custom"}
				]}
			}`))
		case "/api/v1/books/list":
			w.Write([]byte(`{"content":[{"id":"b1","seriesId":"s1","name":"Ch 1","media":{"pagesCount":20},"metadata":{"number":"1","numberSort":1}}],"last":true}`))
		default:
			http.NotFound(w, r)
		}
	})

	s, chs, err := c.GetSeries(t.Context(), "s1")
	if err != nil {
		t.Fatal(err)
	}
	if s.GetTitle() != "Berserk" || s.GetSummary() != "Book summary" || s.GetStatus() != musubiv1.PublicationStatus_PUBLICATION_STATUS_COMPLETED {
		t.Fatalf("series = %+v", s)
	}
	var credits []string
	for _, cr := range s.GetCredits() {
		credits = append(credits, fmt.Sprintf("%s:%v", cr.GetName(), cr.GetRole()))
	}
	wantCredits := []string{
		"Miura:ROLE_WRITER",
		"Miura:ROLE_PENCILLER",
		"Miura:ROLE_INKER",
		"Carol:ROLE_LETTERER",
		"Dark Horse:ROLE_PUBLISHER",
	}
	if !slices.Equal(credits, wantCredits) {
		t.Fatalf("credits = %v, want %v", credits, wantCredits)
	}
	if len(chs) != 1 || chs[0].GetId() != "b1" {
		t.Fatalf("chapters = %+v", chs)
	}
}
