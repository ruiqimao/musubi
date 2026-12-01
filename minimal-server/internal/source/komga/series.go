package komga

import (
	"context"
	"net/url"
	"strings"

	musubiv1 "github.com/ruiqimao/musubi/minimal-server/gen/musubi/v1"
	"github.com/ruiqimao/musubi/minimal-server/internal/source"
	"google.golang.org/protobuf/proto"
)

var _ source.Source = (*Client)(nil)

type authorDTO struct {
	Name string `json:"name"`
	Role string `json:"role"`
}

type seriesDTO struct {
	ID           string `json:"id"`
	LibraryID    string `json:"libraryId"`
	Name         string `json:"name"`
	LastModified string `json:"lastModified"`
	Metadata     struct {
		Status    string    `json:"status"`
		Title     string    `json:"title"`
		Summary   string    `json:"summary"`
		Publisher string    `json:"publisher"`
		Genres    []string  `json:"genres"`
		Links     []linkDTO `json:"links"`
	} `json:"metadata"`
	BooksMetadata struct {
		Authors []authorDTO `json:"authors"`
		Summary string      `json:"summary"`
	} `json:"booksMetadata"`
}

var komgaStatus = map[string]musubiv1.PublicationStatus{
	"ONGOING":   musubiv1.PublicationStatus_PUBLICATION_STATUS_ONGOING,
	"ENDED":     musubiv1.PublicationStatus_PUBLICATION_STATUS_COMPLETED,
	"HIATUS":    musubiv1.PublicationStatus_PUBLICATION_STATUS_HIATUS,
	"ABANDONED": musubiv1.PublicationStatus_PUBLICATION_STATUS_CANCELLED,
}

var komgaRole = map[string]musubiv1.Credit_Role{
	"writer":     musubiv1.Credit_ROLE_WRITER,
	"penciller":  musubiv1.Credit_ROLE_PENCILLER,
	"inker":      musubiv1.Credit_ROLE_INKER,
	"colorist":   musubiv1.Credit_ROLE_COLORIST,
	"letterer":   musubiv1.Credit_ROLE_LETTERER,
	"cover":      musubiv1.Credit_ROLE_COVER,
	"editor":     musubiv1.Credit_ROLE_EDITOR,
	"translator": musubiv1.Credit_ROLE_TRANSLATOR,
}

func (c *Client) GetSeries(ctx context.Context, seriesID string) (*musubiv1.Series, []*musubiv1.Chapter, error) {
	var s seriesDTO
	if err := c.get(ctx, &s, nil, "api", "v1", "series", seriesID); err != nil {
		return nil, nil, err
	}
	q := url.Values{"unpaged": {"true"}, "sort": {"metadata.numberSort,asc"}}
	body := searchDTO{Condition: map[string]any{
		"allOf": []map[string]any{
			{"seriesId": op("is", seriesID)},
			{"deleted": op("isFalse")},
			{"mediaStatus": op("is", "READY")},
		},
	}}
	var books pageDTO[bookDTO]
	if err := c.post(ctx, body, &books, q, "api", "v1", "books", "list"); err != nil {
		return nil, nil, err
	}
	chapters := make([]*musubiv1.Chapter, len(books.Content))
	for i, b := range books.Content {
		chapters[i] = toChapter(b)
	}
	return toSeries(s), chapters, nil
}

func toSeries(s seriesDTO) *musubiv1.Series {
	title := s.Metadata.Title
	if title == "" {
		title = s.Name
	}
	out := &musubiv1.Series{
		Id:        proto.String(s.ID),
		CatalogId: proto.String(s.LibraryID),
		Title:     proto.String(title),
		Genres:    s.Metadata.Genres,
		Cover:     seriesCover(s.ID, s.LastModified),
		Credits:   seriesCredits(s.BooksMetadata.Authors, s.Metadata.Publisher),
		Links:     links(s.Metadata.Links),
	}
	if summary := s.Metadata.Summary; summary != "" {
		out.Summary = proto.String(summary)
	} else if s.BooksMetadata.Summary != "" {
		out.Summary = proto.String(s.BooksMetadata.Summary)
	}
	if st, ok := komgaStatus[s.Metadata.Status]; ok {
		out.Status = st.Enum()
	}
	return out
}

func seriesCredits(authors []authorDTO, publisher string) []*musubiv1.Credit {
	type key struct {
		role musubiv1.Credit_Role
		name string
	}
	seen := map[key]bool{}
	var out []*musubiv1.Credit
	add := func(name string, role musubiv1.Credit_Role) {
		if name == "" || seen[key{role, name}] {
			return
		}
		seen[key{role, name}] = true
		out = append(out, &musubiv1.Credit{Name: proto.String(name), Role: role.Enum()})
	}
	for _, a := range authors {
		if role, ok := komgaRole[strings.ToLower(a.Role)]; ok {
			add(a.Name, role)
		}
	}
	add(publisher, musubiv1.Credit_ROLE_PUBLISHER)
	return out
}
