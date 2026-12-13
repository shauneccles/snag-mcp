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

// Several items go in one call; a size of a product already looked up costs
// no more searches, and an item not in the range is listed, not an error.
func TestGetVariantsBatch(t *testing.T) {
	f := profile(t)
	inner := f.search
	f.search = func(q, aq string) []bunnings.Raw {
		if aq == "@itemnumber==(9100099)" {
			return nil
		}
		return inner(q, aq)
	}
	out, text := call[getVariantsOut](t, f.session(t), "get_variants", map[string]any{
		"item_numbers": []string{"9100012", "9100013", "9100099"}, "location": "3194"})
	if out.ItemNumber != "9100012" || len(out.MoreProducts) != 1 || out.MoreProducts[0].ItemNumber != "9100013" ||
		len(out.MoreProducts[0].Variants) != 3 || !out.MoreProducts[0].Variants[2].ThisItem {
		t.Fatalf("out = %+v", out)
	}
	if len(out.NotFound) != 1 || out.NotFound[0] != "9100099" || !strings.Contains(text, "3 sizes of item 9100013") {
		t.Errorf("not found %v, summary %q", out.NotFound, text)
	}
	if len(f.queries) != 3 {
		t.Errorf("queries = %q: the second size should reuse the first's", f.queries)
	}
}
