package core

import (
	"context"
	"errors"
	"math"
	"testing"

	musubiv1 "github.com/ruiqimao/musubi/minimal-server/gen/musubi/v1"
	"github.com/ruiqimao/musubi/minimal-server/internal/db"
	"github.com/ruiqimao/musubi/minimal-server/internal/db/dbgen"
	"github.com/ruiqimao/musubi/minimal-server/internal/source"
	"google.golang.org/protobuf/proto"
)

func TestReadingStateOperations(t *testing.T) {
	d := openTestDB(t)
	seedCatalog(t, d, "s1", "lib-1")
	var seriesID string
	if err := d.Tx(t.Context(), func(tx *db.Tx) error {
		var err error
		seriesID, err = tx.LocalID(t.Context(), "s1", db.KindSeries, "up-s1")
		return err
	}); err != nil {
		t.Fatal(err)
	}

	reg := source.NewRegistry()
	reg.Register("s1", &fakeSource{
		getSeries: func(context.Context, string) (*musubiv1.Series, []*musubiv1.Chapter, error) {
			return &musubiv1.Series{CatalogId: proto.String("lib-1"), Title: proto.String("S")},
				[]*musubiv1.Chapter{
					{Id: proto.String("up-c1"), Title: proto.String("Ch 1"), SortKey: proto.Float64(1)},
					{Id: proto.String("up-c2"), Title: proto.String("Ch 2"), SortKey: proto.Float64(2)},
				}, nil
		},
	})
	svc := New(d, reg, Config{})

	det, err := svc.GetSeries(t.Context(), seriesID)
	if err != nil {
		t.Fatal(err)
	}
	c1, c2 := det.GetChapters()[0].GetId(), det.GetChapters()[1].GetId()

	// Progress updates page index, last_read_at, and records history.
	st, err := svc.SetChapterProgress(t.Context(), c1, 7)
	if err != nil || st.GetLastPageIndex() != 7 || st.GetLastReadAt() == nil || st.GetRead() {
		t.Fatalf("SetChapterProgress = (%+v, %v)", st, err)
	}
	hist, err := d.Queries().ListHistory(t.Context(), dbgen.ListHistoryParams{BeforeReadAt: math.MaxInt64, Limit: 10})
	if err != nil || len(hist) != 1 || hist[0].ChapterID != c1 {
		t.Fatalf("history = (%+v, %v)", hist, err)
	}

	// Partial bad ID fails atomically without modifying c1.
	if _, err := svc.SetChaptersRead(t.Context(), []string{c1, "missing"}, true); !errors.Is(err, ErrNotFound) {
		t.Fatalf("bad chapter err = %v, want ErrNotFound", err)
	}

	// Mark read preserves progress; mark unread resets progress but keeps last_read_at.
	sts, err := svc.SetChaptersRead(t.Context(), []string{c1}, true)
	if err != nil || !sts[0].GetRead() || sts[0].GetLastPageIndex() != 7 {
		t.Fatalf("mark read = (%+v, %v)", sts, err)
	}
	sts, err = svc.SetChaptersRead(t.Context(), []string{c1}, false)
	if err != nil || sts[0].GetRead() || sts[0].GetLastPageIndex() != 0 || sts[0].GetLastReadAt() == nil {
		t.Fatalf("mark unread = (%+v, %v)", sts, err)
	}

	// SetSeriesRead marks all chapters; bookmarking sets bookmarked.
	sts, err = svc.SetSeriesRead(t.Context(), seriesID, true)
	if err != nil || len(sts) != 2 || !sts[0].GetRead() || !sts[1].GetRead() {
		t.Fatalf("SetSeriesRead = (%+v, %v)", sts, err)
	}
	sts, err = svc.SetChaptersBookmarked(t.Context(), []string{c2}, true)
	if err != nil || !sts[0].GetBookmarked() {
		t.Fatalf("SetChaptersBookmarked = (%+v, %v)", sts, err)
	}
}
