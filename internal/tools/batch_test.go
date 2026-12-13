package tools

import (
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/kensantoso/snag-mcp/internal/bunnings"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// Several products come in one call, priced by one search: the first at the
// top level as a single lookup gives it, the rest after it, and an item not
// in the range listed rather than failing the others.
func TestGetProductBatch(t *testing.T) {
	ref := referenceRaws(t)
	f := newFakeBunnings(t)
	f.search = func(q, aq string) []bunnings.Raw {
		var out []bunnings.Raw
		for _, item := range []string{"9200001", "9200002"} {
			if strings.Contains(aq, item) {
				r := maps.Clone(ref["9100002"])
				r["itemnumber"] = json.RawMessage(`"` + item + `"`)
				out = append(out, r)
			}
		}
		return out
	}
	cs := f.session(t)
	out, text := call[getProductOut](t, cs, "get_product", map[string]any{
		"item_number": "9200001", "item_numbers": []string{"https://www.bunnings.com.au/example-scale_p9200002", "9200009", "I/N: 9200001"},
		"location": "3194"})
	if out.ItemNumber != "9200001" || out.Name == "" || len(out.MoreProducts) != 1 || out.MoreProducts[0].ItemNumber != "9200002" ||
		!slices.Equal(out.NotFound, []string{"9200009"}) || !out.Availability.SoldNearby || !out.MoreProducts[0].Availability.SoldNearby {
		t.Errorf("out = %+v", out)
	}
	if len(f.queries) != 1 || !strings.Contains(text, "9200002 ") || !strings.Contains(text, "Not in the Australian range: 9200009.") {
		t.Errorf("queries %q, text %s", f.queries, text)
	}

	// One item keeps its old shape and its error.
	one, _ := call[getProductOut](t, cs, "get_product", map[string]any{"item_number": "9200002", "location": "3194"})
	if one.ItemNumber != "9200002" || one.MoreProducts != nil || one.NotFound != nil {
		t.Errorf("one = %+v", one)
	}
	for args, want := range map[string]map[string]any{
		"no Bunnings product 9200009": {"item_number": "9200009", "location": "3194"},
		"none of 9200008, 9200009":    {"item_numbers": []string{"9200008", "9200009"}, "location": "3194"},
		"at most 10":                  {"item_numbers": []string{"1000001", "1000002", "1000003", "1000004", "1000005", "1000006", "1000007", "1000008", "1000009", "1000010", "1000011"}},
		"item_number or item_numbers": {"location": "3194"},
	} {
		res, err := cs.CallTool(context.Background(), &mcp.CallToolParams{Name: "get_product", Arguments: want})
		if err != nil || !res.IsError || !strings.Contains(res.Content[0].(*mcp.TextContent).Text, args) {
			t.Errorf("%v: %v %+v", want, err, res)
		}
	}
}

// Reviews for several products come in one call, each its own.
func TestGetReviewsBatch(t *testing.T) {
	api := bvFake(t, func(item, _ string) string {
		return fmt.Sprintf(`{"Results":[{"Rating":4,"Title":"Fine","ReviewText":"Review of %s","TotalPositiveFeedbackCount":1}],
			"Includes":{"Products":{"%s":{"ReviewStatistics":{"TotalReviewCount":2,"AverageOverallRating":4}}}}}`, item, item)
	})
	out, text := call[getReviewsOut](t, sessionFor(t, api), "get_reviews", map[string]any{"item_numbers": []string{"9300001", "9300002"}})
	if out.ItemNumber != "9300001" || len(out.Reviews) != 1 || out.Reviews[0].Text != "Review of 9300001" ||
		len(out.MoreProducts) != 1 || out.MoreProducts[0].ItemNumber != "9300002" || out.MoreProducts[0].Reviews[0].Text != "Review of 9300002" {
		t.Errorf("out = %+v", out)
	}
	if !strings.Contains(text, "9300001: 4.0/5") || !strings.Contains(text, "9300002: 4.0/5") {
		t.Errorf("text = %s", text)
	}
}
