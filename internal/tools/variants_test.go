package tools

import (
	"encoding/json"
	"maps"
	"strings"
	"testing"

	"github.com/kensantoso/snag-mcp/internal/bunnings"
)

// profile is an invented pine profile in three lengths, all at Northfield,
// with the WA-only cement standing in for a size not sold nearby.
func profile(t *testing.T) *fakeBunnings {
	ref := referenceRaws(t)
	length := func(item, name string, price float64) bunnings.Raw {
		r := maps.Clone(ref["9100001"])
		r["itemnumber"] = json.RawMessage(`"` + item + `"`)
		r["name"] = json.RawMessage(`"Example 90 x 45mm Pine ` + name + `"`)
		b, _ := json.Marshal(price)
		r["price_0101"] = b
		r["baseproduct"] = json.RawMessage(`"Base_9100010"`)
		return r
	}
	lengths := []bunnings.Raw{
		length("9100013", "5.4m", 23), length("9100011", "2.4m", 12), length("9100012", "3.6m", 16.5), ref["9100003"],
	}
	f := newFakeBunnings(t)
	f.search = func(q, aq string) []bunnings.Raw {
		switch {
		case aq == "@itemnumber==(9100012)":
			return lengths[2:3]
		case aq == `@baseproduct==("Base_9100010")`:
			return lengths
		}
		t.Errorf("unexpected search %q", aq)
		return nil
	}
	return f
}

// get_variants finds the other lengths through the item's base product, in
// two searches, shortest first, with each one's price and length.
func TestGetVariants(t *testing.T) {
	f := profile(t)
	out, text := call[getVariantsOut](t, f.session(t), "get_variants", map[string]any{"item_number": "9100012", "location": "3194"})
	if len(out.Variants) != 3 || out.NotSoldNearby != 1 {
		t.Fatalf("variants = %+v", out)
	}
	for i, want := range []float64{2400, 3600, 5400} {
		if v := out.Variants[i]; v.LengthMM == nil || *v.LengthMM != want || v.PriceAt != "Northfield" {
			t.Errorf("variant %d = %+v", i, v)
		}
	}
	if !out.Variants[1].ThisItem || out.Variants[1].Price != 16.5 {
		t.Errorf("the item asked about = %+v", out.Variants[1])
	}
	if len(f.queries) != 2 || !strings.Contains(text, "9100013 Example 90 x 45mm Pine 5.4m: $23.00 at Northfield") {
		t.Errorf("queries %q, summary %q", f.queries, text)
	}
}
