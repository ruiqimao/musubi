package komga

import (
	"testing"
	"time"
)

func TestToChapter(t *testing.T) {
	var b bookDTO
	b.ID = "b1"
	b.SeriesID = "s1"
	b.Name = "Vol 1"
	b.Media.PagesCount = 42
	b.Metadata.Number = " 1.5 "
	b.Metadata.NumberSort = 1.5
	b.Metadata.ReleaseDate = "2025-03-14"
	b.Metadata.Links = []linkDTO{{URL: ""}, {URL: "https://example.com"}}

	ch := toChapter(b)
	if ch.GetTitle() != "Vol 1" || ch.GetNumber() != 1.5 || ch.GetSortKey() != 1.5 || ch.GetPageCount() != 42 {
		t.Fatalf("ch = %+v", ch)
	}
	wantDate := time.Date(2025, 3, 14, 0, 0, 0, 0, time.UTC)
	if !ch.GetPublishedAt().AsTime().Equal(wantDate) {
		t.Fatalf("published_at = %v, want %v", ch.GetPublishedAt().AsTime(), wantDate)
	}
	if len(ch.GetLinks()) != 1 || ch.GetLinks()[0] != "https://example.com" {
		t.Fatalf("links = %v", ch.GetLinks())
	}

	// Non-numeric or NaN chapter numbers leave Number unset.
	b.Metadata.Number = "NaN"
	if toChapter(b).Number != nil {
		t.Fatal("expected nil Number for NaN")
	}
}
