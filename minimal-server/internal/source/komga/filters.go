package komga

import (
	"context"
	"net/url"

	musubiv1 "github.com/ruiqimao/musubi/minimal-server/gen/musubi/v1"
	"google.golang.org/protobuf/proto"
)

const (
	filterSort      = "sort"
	filterStatus    = "status"
	filterGenre     = "genre"
	filterTag       = "tag"
	filterPublisher = "publisher"

	sortTitle        = "metadata.titleSort"
	sortCreated      = "created"
	sortLastModified = "lastModified"
	sortReleaseDate  = "booksMetadata.releaseDate"
)

func (c *Client) GetCatalogFilters(ctx context.Context, catalogID string) ([]*musubiv1.FilterGroup, error) {
	if err := c.get(ctx, nil, nil, "api", "v1", "libraries", catalogID); err != nil {
		return nil, err
	}
	filters := []*musubiv1.Filter{
		{
			Id:    proto.String(filterSort),
			Label: proto.String("Sort"),
			Kind: &musubiv1.Filter_Sort{Sort: &musubiv1.FilterSort{
				Options: []*musubiv1.FilterOption{
					opt(sortTitle, "Title"),
					opt(sortCreated, "Date Added"),
					opt(sortLastModified, "Date Updated"),
					opt(sortReleaseDate, "Release Date"),
				},
				DefaultValue: &musubiv1.SortValue{OptionId: proto.String(sortTitle), Ascending: proto.Bool(true)},
			}},
		},
		choices(filterStatus, "Status", []*musubiv1.FilterOption{
			opt("ONGOING", "Ongoing"),
			opt("ENDED", "Completed"),
			opt("HIATUS", "Hiatus"),
			opt("ABANDONED", "Cancelled"),
		}),
	}

	q := url.Values{"library_id": {catalogID}}
	for _, ref := range []struct{ id, label, path string }{
		{filterGenre, "Genre", "genres"},
		{filterTag, "Tag", "tags"},
		{filterPublisher, "Publisher", "publishers"},
	} {
		var values []string
		if err := c.get(ctx, &values, q, "api", "v1", ref.path); err != nil {
			return nil, err
		}
		if len(values) == 0 {
			continue
		}
		opts := make([]*musubiv1.FilterOption, len(values))
		for i, v := range values {
			opts[i] = opt(v, v)
		}
		filters = append(filters, choices(ref.id, ref.label, opts))
	}
	return []*musubiv1.FilterGroup{{Filters: filters}}, nil
}

func opt(id, label string) *musubiv1.FilterOption {
	return &musubiv1.FilterOption{Id: proto.String(id), Label: proto.String(label)}
}

func choices(id, label string, opts []*musubiv1.FilterOption) *musubiv1.Filter {
	return &musubiv1.Filter{
		Id:    proto.String(id),
		Label: proto.String(label),
		Kind:  &musubiv1.Filter_Choices{Choices: &musubiv1.FilterChoices{Options: opts, AllowExclude: proto.Bool(true)}},
	}
}
