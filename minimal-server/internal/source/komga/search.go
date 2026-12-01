package komga

import musubiv1 "github.com/ruiqimao/musubi/minimal-server/gen/musubi/v1"

type searchDTO struct {
	Condition      map[string]any `json:"condition,omitempty"`
	FullTextSearch string         `json:"fullTextSearch,omitempty"`
}

func op(operator string, value ...string) map[string]any {
	m := map[string]any{"operator": operator}
	if len(value) > 0 {
		m["value"] = value[0]
	}
	return m
}

func libraryCondition(libraryID string) []map[string]any {
	return []map[string]any{
		{"libraryId": op("is", libraryID)},
		{"deleted": op("isFalse")},
	}
}

func buildSearch(libraryID string, s *musubiv1.Search) (searchDTO, string) {
	all := libraryCondition(libraryID)
	sort := sortTitle + ",asc"

	for _, f := range s.GetFilters() {
		switch f.GetFilterId() {
		case filterSort:
			if sv := f.GetSort(); sv != nil {
				sort = formatSort(sv)
			}
		case filterStatus:
			all = appendChoices(all, "seriesStatus", f.GetChoices(), true)
		case filterPublisher:
			all = appendChoices(all, "publisher", f.GetChoices(), true)
		case filterGenre:
			all = appendChoices(all, "genre", f.GetChoices(), false)
		case filterTag:
			all = appendChoices(all, "tag", f.GetChoices(), false)
		}
	}
	return searchDTO{
		Condition:      map[string]any{"allOf": all},
		FullTextSearch: s.GetQuery(),
	}, sort
}

func appendChoices(all []map[string]any, field string, c *musubiv1.ChoicesValue, anyIncluded bool) []map[string]any {
	if c == nil {
		return all
	}
	if inc := c.GetIncludedIds(); len(inc) > 0 {
		if anyIncluded && len(inc) > 1 {
			or := make([]map[string]any, len(inc))
			for i, v := range inc {
				or[i] = map[string]any{field: op("is", v)}
			}
			all = append(all, map[string]any{"anyOf": or})
		} else {
			for _, v := range inc {
				all = append(all, map[string]any{field: op("is", v)})
			}
		}
	}
	for _, v := range c.GetExcludedIds() {
		all = append(all, map[string]any{field: op("isNot", v)})
	}
	return all
}

func formatSort(sv *musubiv1.SortValue) string {
	field := sv.GetOptionId()
	switch field {
	case sortTitle, sortCreated, sortLastModified, sortReleaseDate:
	default:
		field = sortTitle
	}
	if sv.GetAscending() {
		return field + ",asc"
	}
	return field + ",desc"
}
