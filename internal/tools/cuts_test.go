package tools

import (
	"context"
	"strings"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// plan_cuts plans at the store's prices, leaving out what is too long to get
// home: six 1.2 m legs with 5.4 m out of reach go two to a 3.6 m board.
func TestPlanCutsTool(t *testing.T) {
	f := profile(t)
	out, text := call[planCutsOut](t, f.session(t), "plan_cuts", map[string]any{
		"item_number": "9100012", "location": "3194", "max_length_mm": 4000,
		"cuts": []map[string]any{{"length_mm": 1200, "quantity": 6, "label": "leg"}},
	})
	if out.Store.ID != "0101" || out.KerfMM != 3 || out.Plan.Cost != 49.5 || len(out.Buy) != 1 ||
		out.Buy[0] != (buyLine{"9100012", "Example 90 x 45mm Pine 3.6m", 3600, 3, 16.5, 49.5}) {
		t.Fatalf("plan = %+v", out)
	}
	reasons := map[string]string{}
	for _, u := range out.Unused {
		reasons[u.ItemNumber] = u.Reason
	}
	if reasons["9100013"] != "longer_than_max_length" || reasons["9100003"] != "not_sold_at_store" {
		t.Errorf("unused = %+v", out.Unused)
	}
	if !strings.Contains(text, "Board 1, 3600 mm: 1200 leg, 1200 leg; offcut 1197 mm") || !strings.Contains(text, "run check_list on buy") {
		t.Errorf("summary = %q", text)
	}

	// A piece longer than anything allowed is refused, naming it.
	res, err := f.session(t).CallTool(context.Background(), &mcp.CallToolParams{Name: "plan_cuts", Arguments: map[string]any{
		"item_number": "9100012", "location": "3194", "max_length_mm": 4000,
		"cuts": []map[string]any{{"length_mm": 4500}},
	}})
	if err != nil || !res.IsError || !strings.Contains(res.Content[0].(*mcp.TextContent).Text, "4500 mm") {
		t.Errorf("too long: %v %+v", err, res)
	}
}
