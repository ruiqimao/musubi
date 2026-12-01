package komga

import (
	"encoding/json/v2"
	"strings"
	"testing"

	musubiv1 "github.com/ruiqimao/musubi/minimal-server/gen/musubi/v1"
	"google.golang.org/protobuf/proto"
)

func TestBuildSearchConditionsAndSort(t *testing.T) {
	body, sort := buildSearch("lib-1", &musubiv1.Search{
		Query: proto.String("berserk"),
		Filters: []*musubiv1.FilterValue{
			{FilterId: proto.String(filterSort), Value: &musubiv1.FilterValue_Sort{
				Sort: &musubiv1.SortValue{OptionId: proto.String(sortCreated), Ascending: proto.Bool(false)},
			}},
			{FilterId: proto.String(filterStatus), Value: &musubiv1.FilterValue_Choices{
				Choices: &musubiv1.ChoicesValue{IncludedIds: []string{"ONGOING", "HIATUS"}},
			}},
			{FilterId: proto.String(filterGenre), Value: &musubiv1.FilterValue_Choices{
				Choices: &musubiv1.ChoicesValue{IncludedIds: []string{"Action", "Fantasy"}, ExcludedIds: []string{"Sports"}},
			}},
		},
	})
	if sort != "created,desc" {
		t.Fatalf("sort = %q, want created,desc", sort)
	}
	raw, err := json.Marshal(body)
	if err != nil {
		t.Fatal(err)
	}
	s := string(raw)
	for _, want := range []string{`"fullTextSearch":"berserk"`, `"anyOf"`, `"seriesStatus"`, `"genre"`, `"isNot"`, `"Sports"`} {
		if !strings.Contains(s, want) {
			t.Errorf("JSON missing %s: %s", want, s)
		}
	}
}
