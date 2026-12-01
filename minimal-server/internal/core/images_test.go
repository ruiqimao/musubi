package core

import (
	"context"
	"errors"
	"io"
	"strings"
	"testing"

	musubiv1 "github.com/ruiqimao/musubi/minimal-server/gen/musubi/v1"
	"github.com/ruiqimao/musubi/minimal-server/internal/db"
	"github.com/ruiqimao/musubi/minimal-server/internal/source"
	"google.golang.org/protobuf/proto"
)

func TestFetchImageAndValidation(t *testing.T) {
	d := openTestDB(t)
	reg := source.NewRegistry()
	reg.Register("s1", &fakeSource{
		fetchImage: func(_ context.Context, ref string) (*source.Image, error) {
			switch ref {
			case "/cover.jpg":
				return &source.Image{Body: io.NopCloser(strings.NewReader("jpeg-data")), ContentType: "image/jpeg", ContentLength: 9}, nil
			case "/evil.html":
				return &source.Image{Body: io.NopCloser(strings.NewReader("<html>")), ContentType: "text/html", ContentLength: 6}, nil
			default:
				return nil, source.ErrNotFound
			}
		},
	})

	var okRef, badRef, goneRef *musubiv1.ImageRef
	var seriesID string
	err := d.Tx(t.Context(), func(tx *db.Tx) error {
		var err error
		if okRef, err = registerImage(t.Context(), tx, "s1", &musubiv1.ImageRef{Path: proto.String("/cover.jpg")}); err != nil {
			return err
		}
		if badRef, err = registerImage(t.Context(), tx, "s1", &musubiv1.ImageRef{Path: proto.String("/evil.html")}); err != nil {
			return err
		}
		if goneRef, err = registerImage(t.Context(), tx, "removed-source", &musubiv1.ImageRef{Path: proto.String("/cover.jpg")}); err != nil {
			return err
		}
		seriesID, err = tx.LocalID(t.Context(), "s1", db.KindSeries, "up-series")
		return err
	})
	if err != nil {
		t.Fatal(err)
	}

	svc := New(d, reg, Config{})

	img, err := svc.FetchImage(t.Context(), okRef.GetPath())
	if err != nil {
		t.Fatal(err)
	}
	body, _ := io.ReadAll(img.Body)
	img.Body.Close()
	if string(body) != "jpeg-data" || img.ContentType != "image/jpeg" {
		t.Fatalf("img = (%q, %q)", body, img.ContentType)
	}

	if _, err := svc.FetchImage(t.Context(), badRef.GetPath()); !errors.Is(err, ErrUnavailable) {
		t.Fatalf("non-image err = %v, want ErrUnavailable", err)
	}

	for _, path := range []string{"/images/" + seriesID, "/images/unknown", goneRef.GetPath()} {
		if _, err := svc.FetchImage(t.Context(), path); !errors.Is(err, ErrNotFound) {
			t.Errorf("%s: err = %v, want ErrNotFound", path, err)
		}
	}
}
