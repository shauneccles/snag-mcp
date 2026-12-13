package tools

import (
	"context"
	"encoding/json"
	"maps"
	"strings"
	"testing"

	"github.com/kensantoso/snag-mcp/internal/bunnings"
	"github.com/kensantoso/snag-mcp/internal/shop"
)

// A line the store cannot fill gets what that store has in stock instead,
// from one search: another size of the same product first named as such,
// something alike in the same category, never the item itself or anything
// not sold there. Lines it can fill cost no search.
func TestAddAlternatives(t *testing.T) {
	ref := referenceRaws(t) // 9100002 is sold In-Store at Northfield
	mk := func(item, name, base string) bunnings.Raw {
		r := maps.Clone(ref["9100002"])
		r["itemnumber"], r["name"], r["baseproduct"] = json.RawMessage(`"`+item+`"`), json.RawMessage(`"`+name+`"`), json.RawMessage(`"`+base+`"`)
		r["categories"] = json.RawMessage(`["|hardware|","|hardware|nuts|lock-nuts|"]`)
		return r
	}
	missing := mk("9100020", "Examplo M8 Nylon Lock Nut - 10 Pack", "Base_20")
	f := newFakeBunnings(t)
	f.search = func(q, aq string) []bunnings.Raw {
		notHere := mk("9100023", "Examplo M8 Nylon Lock Nut - 50 Pack", "Base_20")
		delete(notHere, "fulfilmentoptions_0101")
		return []bunnings.Raw{missing, mk("9100021", "Examplo M8 Nylon Lock Nut - 25 Pack", "Base_20"), notHere,
			mk("9100022", "Other M8 Lock Nut", "Base_22")}
	}
	d := &Deps{API: f.api()}
	st := shop.Store{ID: "0101", Name: "Northfield"}
	lines := []shop.Line{
		{ItemNumber: "9100020", Name: "Examplo M8 Nylon Lock Nut - 10 Pack", Quantity: 2, Status: shop.OutOfStock},
		{ItemNumber: "9100002", Quantity: 1, Status: shop.InStock},
	}
	d.addAlternatives(context.Background(), st, lines, map[string]bunnings.Raw{"9100020": missing, "9100002": ref["9100002"]}, "VICMetro")

	alts := lines[0].Alternatives
	if len(alts) != 2 || alts[0].ItemNumber != "9100021" || alts[0].Why != "other_size" || alts[1].ItemNumber != "9100022" ||
		alts[1].Why != "similar" || alts[0].Price == nil || lines[1].Alternatives != nil {
		t.Fatalf("alternatives = %+v / %+v", alts, lines[1].Alternatives)
	}
	if len(f.queries) != 1 || !strings.Contains(f.queries[0], "@storeswithstock==(0101)") || !strings.Contains(f.queries[0], "NOT @itemnumber==(9100020)") {
		t.Errorf("queries = %q", f.queries)
	}
	pl := &pickList{Store: st, Lines: lines}
	if s := pickSummary(pl, shop.Load{}, nil, nil, "", false); !strings.Contains(s, "instead (other size): 9100021 Examplo M8 Nylon Lock Nut - 25 Pack, $") {
		t.Errorf("summary = %s", s)
	}
}
