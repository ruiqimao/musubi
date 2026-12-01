package komga

import (
	"math"
	"strconv"
	"strings"
	"time"

	musubiv1 "github.com/ruiqimao/musubi/minimal-server/gen/musubi/v1"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/timestamppb"
)

type linkDTO struct {
	URL string `json:"url"`
}

type bookDTO struct {
	ID       string `json:"id"`
	SeriesID string `json:"seriesId"`
	Name     string `json:"name"`
	Media    struct {
		PagesCount int `json:"pagesCount"`
	} `json:"media"`
	Metadata struct {
		Title       string    `json:"title"`
		Number      string    `json:"number"`
		NumberSort  float64   `json:"numberSort"`
		ReleaseDate string    `json:"releaseDate"`
		Links       []linkDTO `json:"links"`
	} `json:"metadata"`
}

func toChapter(b bookDTO) *musubiv1.Chapter {
	title := b.Metadata.Title
	if title == "" {
		title = b.Name
	}
	ch := &musubiv1.Chapter{
		Id:       proto.String(b.ID),
		SeriesId: proto.String(b.SeriesID),
		Title:    proto.String(title),
		SortKey:  proto.Float64(b.Metadata.NumberSort),
		Links:    links(b.Metadata.Links),
	}
	if n, err := strconv.ParseFloat(strings.TrimSpace(b.Metadata.Number), 64); err == nil && !math.IsNaN(n) && !math.IsInf(n, 0) {
		ch.Number = proto.Float64(n)
	}
	if t, err := time.Parse(time.DateOnly, b.Metadata.ReleaseDate); err == nil {
		ch.PublishedAt = timestamppb.New(t)
	}
	if b.Media.PagesCount > 0 {
		ch.PageCount = proto.Uint32(uint32(b.Media.PagesCount))
	}
	return ch
}

func links(raw []linkDTO) []string {
	var out []string
	for _, l := range raw {
		if l.URL != "" {
			out = append(out, l.URL)
		}
	}
	return out
}
