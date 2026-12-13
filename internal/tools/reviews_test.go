package tools

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/kensantoso/snag-mcp/internal/bunnings"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// When every review is syndicated, Bazaarvoice ignores a sort by helpful
// votes. The tool asks again for newest first, and says that is what they
// are, rather than claiming an order it did not ask for. A review with no
// date has no date, not 0001-01-01.
func TestReviewsSyndicatedAreRequestedNewestFirst(t *testing.T) {
	var sorts []string
	api := bvFake(t, func(item, sort string) string {
		sorts = append(sorts, sort)
		date := `"2026-10-08T01:00:00.000+00:00"`
		if strings.HasPrefix(sort, "SubmissionTime") {
			date = `null`
		}
		return fmt.Sprintf(`{"Results":[{"Rating":5,"Title":"Good","ReviewText":"Works","SubmissionTime":%s,
			"TotalPositiveFeedbackCount":0,"IsSyndicated":true,"SyndicationSource":{"Name":"Example Maker"}}],
			"Includes":{"Products":{"9300002":{"ReviewStatistics":{"TotalReviewCount":3339,"AverageOverallRating":4.6}}}}}`, date)
	})
	cs := sessionFor(t, api)

	res, err := cs.CallTool(context.Background(), &mcp.CallToolParams{Name: "get_reviews", Arguments: map[string]any{"item_number": "9300002"}})
	if err != nil || res.IsError {
		t.Fatalf("%v %+v", err, res)
	}
	var out getReviewsOut
	b, _ := json.Marshal(res.StructuredContent)
	json.Unmarshal(b, &out)
	if len(sorts) != 2 || !strings.HasPrefix(sorts[0], "TotalPositiveFeedbackCount:desc") || sorts[1] != "SubmissionTime:desc" {
		t.Errorf("sorts requested = %q", sorts)
	}
	if out.Sort != "recent" || !strings.Contains(out.Note, "syndicated from Example Maker") || len(out.Reviews) != 1 || out.Reviews[0].Date != "" {
		t.Errorf("out = %+v", out)
	}
	text := res.Content[0].(*mcp.TextContent).Text
	if !strings.Contains(text, "newest first") || strings.Contains(text, "most helpful") || strings.Contains(text, "0001") || strings.Contains(text, "(, ") {
		t.Errorf("text = %s", text)
	}
	if strings.Contains(string(res.Content[1].(*mcp.TextContent).Text), `"date"`) {
		t.Error("an absent date is in the JSON")
	}
}

// bvFake serves Bazaarvoice's widget config, the reviews body that reviews
// gives for the item and sort asked for, and no questions, and returns a
// client that reads it.
func bvFake(t *testing.T, reviews func(item, sort string) string) *bunnings.Client {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/config.js":
			fmt.Fprintf(w, `{"mprAPIKey":"%s"}`, strings.Repeat("x", 24)) // any 20+ letters
		case "/data/reviews.json":
			fmt.Fprint(w, reviews(strings.TrimPrefix(r.URL.Query()["Filter"][0], "ProductId:"), r.URL.Query().Get("Sort")))
		case "/data/questions.json":
			fmt.Fprint(w, `{"TotalResults":0,"Results":[]}`)
		}
	}))
	t.Cleanup(srv.Close)
	api := bunnings.New(2)
	api.BVConfigURL, api.BVBaseURL = srv.URL+"/config.js", srv.URL+"/data"
	return api
}

// A share of recommenders is given only when enough answered: one "no" among
// 49 reviews averaging 4.7 read as "0% would recommend".
func TestReviewsRecommendShare(t *testing.T) {
	rec, not := 0, 1
	api := bvFake(t, func(item, _ string) string {
		return fmt.Sprintf(`{"Results":[{"Rating":5,"Title":"Good","ReviewText":"Works"}],
			"Includes":{"Products":{"%s":{"ReviewStatistics":{"TotalReviewCount":49,"AverageOverallRating":4.73,
			"RecommendedCount":%d,"NotRecommendedCount":%d}}}}}`, item, rec, not)
	})
	cs := sessionFor(t, api)
	out, text := call[getReviewsOut](t, cs, "get_reviews", map[string]any{"item_number": "9300002"})
	if out.RecommendedPct != nil || out.RecommendAnswered != 1 || !strings.Contains(text, "0 of 1 who answered would recommend") {
		t.Errorf("one answer: pct %v, answered %d, %q", out.RecommendedPct, out.RecommendAnswered, text)
	}
	rec, not = 30, 10
	out, text = call[getReviewsOut](t, cs, "get_reviews", map[string]any{"item_number": "9300003"})
	if out.RecommendedPct == nil || *out.RecommendedPct != 75 || !strings.Contains(text, "75% of 40 who answered would recommend") {
		t.Errorf("forty answers: pct %v, %q", out.RecommendedPct, text)
	}
}
