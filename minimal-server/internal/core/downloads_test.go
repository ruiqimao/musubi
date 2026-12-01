package core

import (
	"archive/zip"
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	musubiv1 "github.com/ruiqimao/musubi/minimal-server/gen/musubi/v1"
	"github.com/ruiqimao/musubi/minimal-server/internal/db"
	"github.com/ruiqimao/musubi/minimal-server/internal/source"
	"google.golang.org/protobuf/proto"
)

func TestChapterDownloadsBuildCacheAndCleanup(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		d, err := db.Open(t.Context(), filepath.Join(t.TempDir(), "musubi.db"))
		if err != nil {
			t.Fatal(err)
		}
		defer d.Close()

		seedCatalog(t, d, "s1", "lib-1")
		var seriesID string
		if err := d.Tx(t.Context(), func(tx *db.Tx) error {
			var err error
			seriesID, err = tx.LocalID(t.Context(), "s1", db.KindSeries, "up-s1")
			return err
		}); err != nil {
			t.Fatal(err)
		}

		var pageFetches int
		reg := source.NewRegistry()
		reg.Register("s1", &fakeSource{
			getSeries: func(context.Context, string) (*musubiv1.Series, []*musubiv1.Chapter, error) {
				return &musubiv1.Series{CatalogId: proto.String("lib-1"), Title: proto.String("S")},
					[]*musubiv1.Chapter{{Id: proto.String("up-c1"), Title: proto.String("Ch 1"), SortKey: proto.Float64(1)}}, nil
			},
			listPages: func(context.Context, string) ([]*musubiv1.Page, error) {
				pageFetches++
				return []*musubiv1.Page{
					{Image: &musubiv1.ImageRef{Path: proto.String("/p0")}},
					{Image: &musubiv1.ImageRef{Path: proto.String("/p1")}},
				}, nil
			},
			fetchImage: func(_ context.Context, ref string) (*source.Image, error) {
				return &source.Image{Body: io.NopCloser(strings.NewReader("img:" + ref)), ContentType: "image/jpeg", ContentLength: int64(4 + len(ref))}, nil
			},
		})

		dir := filepath.Join(t.TempDir(), "downloads")
		svc := New(d, reg, Config{
			DownloadsDir:         dir,
			DownloadTTL:          time.Hour,
			DownloadBuildTimeout: time.Minute,
		})

		det, err := svc.GetSeries(t.Context(), seriesID)
		if err != nil {
			t.Fatal(err)
		}
		chID := det.GetChapters()[0].GetId()

		if _, err := svc.CreateChapterDownloads(t.Context(), []string{chID, "missing"}); !errors.Is(err, ErrNotFound) {
			t.Fatalf("missing chapter err = %v, want ErrNotFound", err)
		}
		dls, err := svc.CreateChapterDownloads(t.Context(), []string{chID})
		if err != nil || len(dls) != 1 || !strings.HasPrefix(dls[0].GetDownloadPath(), "/downloads/") {
			t.Fatalf("CreateChapterDownloads = (%+v, %v)", dls, err)
		}

		// First open builds ZIP; second reuses cached file without calling ListPages again.
		f, _, err := svc.OpenDownload(t.Context(), dls[0].GetDownloadPath())
		if err != nil {
			t.Fatal(err)
		}
		info, _ := f.Stat()
		zr, err := zip.NewReader(f, info.Size())
		if err != nil {
			t.Fatal(err)
		}
		files := map[string][]byte{}
		for _, entry := range zr.File {
			rc, err := entry.Open()
			if err != nil {
				t.Fatal(err)
			}
			b, _ := io.ReadAll(rc)
			rc.Close()
			files[entry.Name] = b
		}
		f.Close()

		var manifest musubiv1.ListPagesResponse
		if err := proto.Unmarshal(files["pages.pb"], &manifest); err != nil || len(manifest.GetPages()) != 2 {
			t.Fatalf("manifest = (%+v, %v)", &manifest, err)
		}
		if string(files["pages/0"]) != "img:/p0" || string(files["pages/1"]) != "img:/p1" {
			t.Fatalf("pages = (%q, %q)", files["pages/0"], files["pages/1"])
		}

		f2, _, err := svc.OpenDownload(t.Context(), dls[0].GetDownloadPath())
		if err != nil {
			t.Fatal(err)
		}
		f2.Close()
		if pageFetches != 1 {
			t.Fatalf("pageFetches = %d, want 1", pageFetches)
		}
		if _, _, err := svc.OpenDownload(t.Context(), "/downloads/unknown"); !errors.Is(err, ErrNotFound) {
			t.Fatalf("unknown token err = %v, want ErrNotFound", err)
		}

		// After TTL expires, token is rejected and cleanup removes the archive file.
		time.Sleep(time.Hour + time.Second)
		if _, _, err := svc.OpenDownload(t.Context(), dls[0].GetDownloadPath()); !errors.Is(err, ErrNotFound) {
			t.Fatalf("expired token err = %v, want ErrNotFound", err)
		}
		if err := svc.cleanupDownloads(t.Context()); err != nil {
			t.Fatal(err)
		}
		if _, err := os.Stat(filepath.Join(dir, chID+".zip")); !errors.Is(err, os.ErrNotExist) {
			t.Fatalf("archive still exists after cleanup: %v", err)
		}
	})
}
