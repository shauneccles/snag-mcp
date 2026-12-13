package tools

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"maps"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"

	"github.com/kensantoso/snag-mcp/internal/bunnings"
	"github.com/kensantoso/snag-mcp/internal/shop"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// fakeBunnings is the guest login, the store list (Northfield, an invented
// store, alone) and Coveo
// search, with search answered by a test function and every query recorded.
type fakeBunnings struct {
	*httptest.Server
	brands []string            // the brands-near facet
	facets map[string][]string // other facets, by field
	search func(q, aq string) []bunnings.Raw

	mu      sync.Mutex
	queries []string // "q | aq" of each product search
}

func newFakeBunnings(t *testing.T) *fakeBunnings {
	f := &fakeBunnings{}
	f.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/connect/authorize":
			http.SetCookie(w, &http.Cookie{Name: "idsrv", Value: "x", Path: "/"})
			http.Redirect(w, r, "/callback", http.StatusFound)
			return
		case "/callback":
			http.Redirect(w, r, "https://www.bunnings.com.au/static/guest.html#access_token=T&expires_in=432000", http.StatusFound)
			return
		case "/_apis/v1/stores":
			fmt.Fprint(w, `{"statusDetails":{"state":"SUCCESS"},"data":{"pagination":{"totalPages":1},"stores":[
				{"name":"0101","displayName":"Northfield","pricingRegion":"VICMetro","geoPoint":{"latitude":-37.98,"longitude":145.07},
				 "address":{"region":{"isocode":"VIC"},"phone":"03 9000 0000","formattedAddress":"1 Example Road, VIC, 3999, Northfield"},
				 "timeZone":"Australia/Melbourne","storeServices":["we-cut-timber","courtesy-trailer"],"hasClickAndCollect":true,
				 "openingHours":{"weekDayOpeningList":[
					{"weekDay":"MONDAY","openingTime":{"hour":6,"minute":0,"formattedHour":"6:00 am"},"closingTime":{"hour":9,"minute":0,"formattedHour":"9:00 pm"}},
					{"weekDay":"TUESDAY","openingTime":{"hour":6,"minute":0,"formattedHour":"6:00 am"},"closingTime":{"hour":9,"minute":0,"formattedHour":"9:00 pm"}},
					{"weekDay":"WEDNESDAY","openingTime":{"hour":6,"minute":0,"formattedHour":"6:00 am"},"closingTime":{"hour":9,"minute":0,"formattedHour":"9:00 pm"}},
					{"weekDay":"THURSDAY","openingTime":{"hour":6,"minute":0,"formattedHour":"6:00 am"},"closingTime":{"hour":9,"minute":0,"formattedHour":"9:00 pm"}},
					{"weekDay":"FRIDAY","openingTime":{"hour":6,"minute":0,"formattedHour":"6:00 am"},"closingTime":{"hour":9,"minute":0,"formattedHour":"9:00 pm"}},
					{"weekDay":"SATURDAY","openingTime":{"hour":7,"minute":30,"formattedHour":"7:30 am"},"closingTime":{"hour":7,"minute":0,"formattedHour":"7:00 pm"}},
					{"weekDay":"SUNDAY","closed":true}]}}]}}`)
			return
		case "/_apis/v1/coveo/search":
		default:
			if item, ok := strings.CutPrefix(r.URL.Path, "/_apis/v1/products/"); ok {
				b, err := os.ReadFile("../shop/testdata/products/" + item + ".json")
				if err != nil {
					http.NotFound(w, r)
					return
				}
				fmt.Fprintf(w, `{"statusDetails":{"state":"SUCCESS"},"data":%s}`, b)
				return
			}
			t.Errorf("unexpected request %s", r.URL)
			http.NotFound(w, r)
			return
		}
		var body struct {
			Q       string           `json:"q"`
			AQ      string           `json:"aq"`
			GroupBy []map[string]any `json:"groupBy"`
			Count   int              `json:"numberOfResults"`
		}
		b, _ := io.ReadAll(r.Body)
		json.Unmarshal(b, &body)
		var data struct {
			TotalCount int              `json:"totalCount"`
			Results    []map[string]any `json:"results"`
			GroupBy    []map[string]any `json:"groupByResults"`
		}
		if len(body.GroupBy) > 0 {
			// A facet, alone (no results asked for) or beside a search.
			var vals []map[string]any
			field, _ := body.GroupBy[0]["field"].(string)
			src := f.brands
			if field != "@brandname" {
				src = f.facets[field]
			}
			for _, b := range src {
				vals = append(vals, map[string]any{"value": b, "numberOfResults": 1})
			}
			data.GroupBy = []map[string]any{{"values": vals}}
		}
		if len(body.GroupBy) == 0 || body.Count > 0 {
			f.mu.Lock()
			f.queries = append(f.queries, body.Q+" | "+body.AQ)
			f.mu.Unlock()
			hits := f.search(body.Q, body.AQ)
			for _, raw := range hits[:min(len(hits), body.Count)] {
				data.Results = append(data.Results, map[string]any{"raw": raw})
			}
			data.TotalCount = len(hits)
		}
		json.NewEncoder(w).Encode(map[string]any{"statusDetails": map[string]any{"state": "SUCCESS"}, "data": data})
	}))
	t.Cleanup(f.Close)
	return f
}

// session runs the tools against the fake over an in-memory MCP connection.
func (f *fakeBunnings) session(t *testing.T) *mcp.ClientSession {
	t.Helper()
	return sessionFor(t, f.api())
}

// api is a client for the fake.
func (f *fakeBunnings) api() *bunnings.Client {
	api := bunnings.New(2)
	api.AuthURL, api.BaseURL = f.URL+"/connect/authorize", f.URL+"/_apis"
	return api
}

// sessionFor runs the tools over api through an in-memory MCP connection.
func sessionFor(t *testing.T, api *bunnings.Client) *mcp.ClientSession {
	t.Helper()
	return sessionWith(t, &Deps{API: api, ConfigPath: filepath.Join(t.TempDir(), "config.json")})
}

// sessionWith runs the tools over d through an in-memory MCP connection.
func sessionWith(t *testing.T, d *Deps) *mcp.ClientSession {
	t.Helper()
	srv := mcp.NewServer(&mcp.Implementation{Name: "t", Version: "1"}, nil)
	Register(srv, d)
	ct, st := mcp.NewInMemoryTransports()
	ctx := context.Background()
	if _, err := srv.Connect(ctx, st, nil); err != nil {
		t.Fatal(err)
	}
	cs, err := mcp.NewClient(&mcp.Implementation{Name: "c", Version: "1"}, nil).Connect(ctx, ct, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { cs.Close() })
	return cs
}

// call calls a tool that must succeed, and returns its structured result and
// the summary it leads with.
func call[T any](t *testing.T, cs *mcp.ClientSession, tool string, args map[string]any) (T, string) {
	t.Helper()
	var out T
	res, err := cs.CallTool(context.Background(), &mcp.CallToolParams{Name: tool, Arguments: args})
	if err != nil || res.IsError {
		t.Fatalf("%s: %v %+v", tool, err, res)
	}
	b, _ := json.Marshal(res.StructuredContent)
	json.Unmarshal(b, &out)
	return out, res.Content[0].(*mcp.TextContent).Text
}

func searchTool(t *testing.T, cs *mcp.ClientSession, args map[string]any) searchOut {
	t.Helper()
	out, _ := call[searchOut](t, cs, "search_products", args)
	return out
}

// referenceRaws are the invented search hits from the shop package's tests.
func referenceRaws(t *testing.T) map[string]bunnings.Raw {
	t.Helper()
	b, err := os.ReadFile("../shop/testdata/reference_items.json")
	if err != nil {
		t.Fatal(err)
	}
	var list []bunnings.Raw
	if err := json.Unmarshal(b, &list); err != nil {
		t.Fatal(err)
	}
	out := map[string]bunnings.Raw{}
	for _, r := range list {
		out[r.Str("itemnumber")] = r
	}
	return out
}

// with is a copy of r with string fields set, as pairs of name and value:
// another item made from a reference one.
func with(r bunnings.Raw, fields ...string) bunnings.Raw {
	r = maps.Clone(r)
	for i := 0; i+1 < len(fields); i += 2 {
		r[fields[i]] = json.RawMessage(strconv.Quote(fields[i+1]))
	}
	return r
}

// A brand filter narrows a search; it never widens what counts as available.
// Even if the brand matched and Coveo returned the trap items, the WA-only
// cement (a stale $1.54 at Northfield, no in-store fulfilment) and the
// marketplace shower seat are dropped, through the any-word retry as well.
func TestBrandFilterKeepsTrapItemsOut(t *testing.T) {
	ref := referenceRaws(t)
	f := newFakeBunnings(t)
	f.brands = []string{"Westward Cement", "Regal Bathroom", "Tusker"}
	f.search = func(q, aq string) []bunnings.Raw {
		return []bunnings.Raw{ref["9100003"], ref["9100005"]}
	}
	cs := f.session(t)
	for _, c := range []struct{ brand, query string }{{"westward", "cement"}, {"regal", "shower seat"}} {
		out := searchTool(t, cs, map[string]any{"query": c.query, "brand": c.brand, "location": "3194"})
		if len(out.Products) != 0 || len(out.BrandsMatched) != 1 || out.ExcludedNotNearby != 2 {
			t.Errorf("brand %s: products %+v, matched %v, excluded %d", c.brand, out.Products, out.BrandsMatched, out.ExcludedNotNearby)
		}
	}
	// Each brand search, and the any-word retry of the two-word one, went
	// out with both the availability clause and the brand clause.
	if len(f.queries) != 3 || !strings.HasPrefix(f.queries[2], "shower OR seat |") {
		t.Fatalf("queries = %q", f.queries)
	}
	for _, q := range f.queries {
		if !strings.Contains(q, `@fulfilmentoptions_0101==("In-Store","Click & Collect")`) || !strings.Contains(q, "NOT @sellername") || !strings.Contains(q, "@brandname==(") {
			t.Errorf("query %q lacks the availability or brand clause", q)
		}
	}
}

// Within a brand, a query whose every word matches nothing is retried once on
// any word, and the result says so.
func TestBrandSearchRetriesOnAnyWord(t *testing.T) {
	ref := referenceRaws(t)
	connector := maps.Clone(ref["9100002"]) // sold In-Store at Northfield
	connector["itemnumber"], connector["name"], connector["brandname"] = json.RawMessage(`"9100006"`),
		json.RawMessage(`"FlowLink-PEX 16 x 20mm Female Connector"`), json.RawMessage(`"FlowLink"`)
	f := newFakeBunnings(t)
	f.brands = []string{"FlowLink", "PipeWolf"}
	f.search = func(q, aq string) []bunnings.Raw {
		if strings.Contains(q, " OR ") {
			return []bunnings.Raw{connector}
		}
		return nil
	}
	out := searchTool(t, f.session(t), map[string]any{"query": "FlowLink PEX 16mm female", "brand": "flowlink", "location": "3194"})
	if !out.MatchedAnyWord || len(out.Products) != 1 || out.Products[0].ItemNumber != "9100006" || !strings.Contains(out.Note, "every word") {
		t.Errorf("out = %+v", out)
	}
	// Without the size first, then on any word.
	if len(f.queries) != 3 || !strings.HasPrefix(f.queries[0], "PEX 16mm female |") || !strings.Contains(f.queries[0], `@brandname==("FlowLink")`) ||
		!strings.HasPrefix(f.queries[1], "PEX female |") ||
		!strings.Contains(f.queries[2], " OR ") || strings.Contains(strings.ToLower(f.queries[2]), "flowlink |") {
		t.Errorf("queries = %q", f.queries)
	}

	// A query that is only the brand searches with the brand word, not an
	// empty expression.
	f.queries = nil
	searchTool(t, f.session(t), map[string]any{"query": "FlowLink", "brand": "flowlink", "location": "3194"})
	if len(f.queries) == 0 || !strings.HasPrefix(f.queries[0], "FlowLink |") {
		t.Errorf("brand-only query sent as %q", f.queries)
	}
}

// A scanned barcode is looked up as a barcode, not as words, and a hit that
// does not list exactly that barcode is not taken for it.
func TestSearchByBarcode(t *testing.T) {
	ref := referenceRaws(t)
	bits, near := maps.Clone(ref["9100002"]), maps.Clone(ref["9100004"])
	bits["barcodes"] = json.RawMessage(`"0000000000017;9300000000016"`)
	near["barcodes"] = json.RawMessage(`"93000000000160"`)
	f := newFakeBunnings(t)
	f.search = func(q, aq string) []bunnings.Raw { return []bunnings.Raw{near, bits} }
	out := searchTool(t, f.session(t), map[string]any{"query": " 9300000000016 ", "location": "3194"})
	if out.Barcode != "9300000000016" || len(out.Products) != 1 || out.Products[0].ItemNumber != "9100002" {
		t.Fatalf("barcode search = %+v", out)
	}
	if len(f.queries) != 1 || !strings.HasPrefix(f.queries[0], " | ") || !strings.Contains(f.queries[0], `@barcodes="9300000000016"`) {
		t.Errorf("queries = %q", f.queries)
	}
	// Seven digits is an item number's length, not a barcode's.
	if _, ok := shop.Barcode("0563516"); ok {
		t.Error("an item number read as a barcode")
	}
	f.search = func(q, aq string) []bunnings.Raw { return nil }
	out = searchTool(t, f.session(t), map[string]any{"query": "9300000000023", "location": "3194"})
	if len(out.Products) != 0 || !strings.Contains(out.Note, "does not list every barcode") {
		t.Errorf("unknown barcode = %+v", out)
	}
}

// A treatment filter is matched to the treatment values sold nearby and sent
// as those values; each hit says its treatment and grade as published. A
// treatment nothing nearby has lists the ones that are, and searches nothing.
func TestTimberFilters(t *testing.T) {
	ref := referenceRaws(t)
	post := maps.Clone(ref["9100004"])
	post["cl_treatment_type"] = json.RawMessage(`"CCA H4"`)
	post["cl_structural_grade"] = json.RawMessage(`"F7"`)
	f := newFakeBunnings(t)
	f.facets = map[string][]string{"@cl_treatment_type": {"Un-Treated", "H3", "CCA H4", "H4", "Tanalith E"}}
	f.search = func(q, aq string) []bunnings.Raw { return []bunnings.Raw{post} }
	cs := f.session(t)
	out, text := call[searchOut](t, cs, "search_products", map[string]any{"query": "treated pine", "treatment": "H4", "location": "3194"})
	if len(out.Products) != 1 || out.Products[0].Timber == nil || out.Products[0].Timber.Treatment != "CCA H4" {
		t.Fatalf("products = %+v", out.Products)
	}
	if got := out.FiltersMatched["treatment"]; len(got) != 2 || got[0] != "CCA H4" || got[1] != "H4" {
		t.Errorf("filters_matched = %v", out.FiltersMatched)
	}
	if len(f.queries) != 1 || !strings.Contains(f.queries[0], `@cl_treatment_type==("CCA H4","H4")`) {
		t.Errorf("queries = %q", f.queries)
	}
	if !strings.Contains(text, "Treatment: CCA H4, H4.") || !strings.Contains(text, "[CCA H4, F7]") {
		t.Errorf("summary = %q", text)
	}

	out = searchTool(t, cs, map[string]any{"query": "treated pine", "treatment": "H5", "location": "3194"})
	if len(out.Products) != 0 || len(out.FilterValues["treatment"]) != 5 || !strings.Contains(out.Note, `treatment like "H5"`) {
		t.Errorf("unmatched treatment = %+v", out)
	}
	if len(f.queries) != 1 {
		t.Errorf("an unmatched filter still searched: %q", f.queries)
	}
}

// Every search says which categories its matches fall in, and a category
// from that list narrows the next search, with or without words.
func TestSearchCategories(t *testing.T) {
	ref := referenceRaws(t)
	f := newFakeBunnings(t)
	f.facets = map[string][]string{"@categories": {"|hardware|", "|hardware|hooks|picture-hanging-hooks|", "|tools|measuring|scales|"}}
	f.search = func(q, aq string) []bunnings.Raw { return []bunnings.Raw{ref["9100002"]} }
	cs := f.session(t)
	out, text := call[searchOut](t, cs, "search_products", map[string]any{"query": "hanging scale", "location": "3194"})
	if len(out.Categories) != 2 || out.Categories[0].Name != "picture hanging hooks" || out.Categories[1].ID != "|tools|measuring|scales|" {
		t.Fatalf("categories = %+v", out.Categories)
	}
	if !strings.Contains(text, "scales (1, |tools|measuring|scales|)") {
		t.Errorf("summary = %q", text)
	}

	f.queries = nil
	call[searchOut](t, cs, "search_products", map[string]any{"category": "|tools|measuring|scales|", "location": "3194"})
	if len(f.queries) != 1 || !strings.HasPrefix(f.queries[0], " | ") || !strings.Contains(f.queries[0], `@categories=="|tools|measuring|scales|"`) {
		t.Errorf("category search sent %q", f.queries)
	}

	res, err := cs.CallTool(context.Background(), &mcp.CallToolParams{Name: "search_products",
		Arguments: map[string]any{"query": "scale", "category": "scales", "location": "3194"}})
	if err != nil || !res.IsError || !strings.Contains(res.Content[0].(*mcp.TextContent).Text, "starts and ends with |") {
		t.Errorf("a category name, not an id, = %v %+v", err, res)
	}
}

// A size the store does not stock is dropped once, and the result says so.
func TestSearchDropsSizes(t *testing.T) {
	ref := referenceRaws(t)
	f := newFakeBunnings(t)
	f.search = func(q, aq string) []bunnings.Raw {
		if q == "dowel" {
			return []bunnings.Raw{ref["9100002"]}
		}
		return nil
	}
	out, text := call[searchOut](t, f.session(t), "search_products", map[string]any{"query": "dowel 14mm", "location": "3194"})
	if len(out.Products) != 1 || !slices.Equal(out.DroppedWords, []string{"14mm"}) || out.MatchedAnyWord || !strings.Contains(text, "with 14mm") {
		t.Errorf("out = %+v\n%s", out, text)
	}
	if len(f.queries) != 2 {
		t.Errorf("queries = %q", f.queries)
	}
}

// When nothing nearby matches even loosely, the result says whether Bunnings
// lists the words at all, so the agent stops rephrasing.
func TestSearchListedNotNearby(t *testing.T) {
	ref := referenceRaws(t)
	f := newFakeBunnings(t)
	f.search = func(q, aq string) []bunnings.Raw {
		if strings.Contains(aq, "fulfilmentoptions") {
			return nil
		}
		named := with(ref["9100002"], "name", "Example 1kg PLA Print Filament")
		return []bunnings.Raw{named, ref["9100004"]} // the second is a partial match
	}
	out, text := call[searchOut](t, f.session(t), "search_products", map[string]any{"query": "PLA filament 1.75mm", "location": "3194"})
	if len(out.Products) != 0 || out.ListedNotNearby == nil || *out.ListedNotNearby != 1 || !strings.Contains(text, "online, marketplace") ||
		!slices.Equal(out.ListedExamples, []string{"Example 1kg PLA Print Filament"}) {
		t.Errorf("out = %+v\n%s", out, text)
	}
	// The words as asked, without the size, then the listing, which ends it.
	if len(f.queries) != 3 || !strings.HasPrefix(f.queries[2], "PLA filament |") || strings.Contains(f.queries[2], "fulfilmentoptions") {
		t.Errorf("queries = %q", f.queries)
	}

	// Listed nowhere: most of the words, as loose matches.
	f.queries = nil
	f.search = func(q, aq string) []bunnings.Raw {
		if q == "(luggage scale) OR (travel scale) OR (travel luggage)" {
			return []bunnings.Raw{ref["9100002"]}
		}
		return nil
	}
	out, text = call[searchOut](t, f.session(t), "search_products", map[string]any{"query": "travel luggage scale", "location": "3194"})
	if !out.MatchedAnyWord || len(out.Products) != 1 || out.ListedNotNearby == nil || *out.ListedNotNearby != 0 || len(f.queries) != 3 ||
		!strings.Contains(out.Note, "check its spelling") {
		t.Errorf("out = %+v\n%s\n%q", out, text, f.queries)
	}
	f.search = func(q, aq string) []bunnings.Raw { return nil }
	out, text = call[searchOut](t, f.session(t), "search_products", map[string]any{"query": "spring balance", "location": "3194"})
	if out.ListedNotNearby == nil || *out.ListedNotNearby != 0 || !strings.Contains(text, "lists nothing") {
		t.Errorf("out = %+v\n%s", out, text)
	}
}

// Bunnings matches part of a query, so a page of products can hold none with
// every word. Each says what it lacks, and one listing check says whether
// Bunnings names one with every word anywhere.
func TestSearchPartialMatches(t *testing.T) {
	ref := referenceRaws(t)
	galv := with(ref["9100004"], "itemnumber", "9200001", "name", "Example M8 x 1.2m Galvanised Threaded Rod")
	zinc := with(ref["9100004"], "itemnumber", "9200002", "name", "Example M10 x 1m Zinc Plated Threaded Rods")
	listed := []bunnings.Raw{{"name": json.RawMessage(`"Example M8 x 1m Zinc Plated Threaded Rod"`)}}
	f := newFakeBunnings(t)
	f.search = func(q, aq string) []bunnings.Raw {
		if !strings.Contains(aq, "@sellername") { // the listing check: any region, no stock filter
			return listed
		}
		return []bunnings.Raw{galv, zinc}
	}
	cs := f.session(t)
	out, text := call[searchOut](t, cs, "search_products", map[string]any{"query": "M8 zinc threaded rod", "location": "3194"})
	if !out.PartialMatches || len(out.Products) != 2 {
		t.Fatalf("out = %+v", out)
	}
	if got := out.Products[0].LacksWords; !slices.Equal(got, []string{"zinc"}) {
		t.Errorf("galvanised rod lacks %v", got)
	}
	if got := out.Products[1].LacksWords; !slices.Equal(got, []string{"M8"}) {
		t.Errorf("M10 rod lacks %v (a plural name still has rod)", got)
	}
	if out.ListedNotNearby == nil || *out.ListedNotNearby != 1 || !strings.Contains(out.Note, `lists 1 product named with every word of "M8 zinc threaded rod"`) {
		t.Errorf("listed = %v, note = %q", out.ListedNotNearby, out.Note)
	}
	if !strings.Contains(text, "Threaded Rod: ") || !strings.Contains(text, "(lacks zinc)") {
		t.Errorf("summary = %q", text)
	}

	listed = nil
	out = searchTool(t, cs, map[string]any{"query": "M8 zinc threaded rod 1m", "location": "3194"})
	if !strings.Contains(out.Note, "Bunnings lists nothing named with every word") {
		t.Errorf("nothing listed: note = %q", out.Note)
	}

	// One product with every word: no partial check, no extra request.
	f.queries = nil
	out = searchTool(t, cs, map[string]any{"query": "M8 threaded rod", "location": "3194"})
	if out.PartialMatches || len(out.Products[0].LacksWords) != 0 || len(f.queries) != 1 {
		t.Errorf("a full match: %+v, queries %q", out, f.queries)
	}

	// A word the product's categories hold is not lacking: Bunnings files the
	// rod under a category that says what its name leaves out.
	galv["categories"] = json.RawMessage(`["|building-hardware|fasteners-fixings|zinc-threaded-rod|"]`)
	f.queries = nil
	out = searchTool(t, cs, map[string]any{"query": "M8 zinc threaded rod", "location": "3194"})
	if out.PartialMatches || len(out.Products[0].LacksWords) != 0 || len(f.queries) != 1 {
		t.Errorf("named by its category: %+v, queries %q", out, f.queries)
	}

	// A query the agent writes as an expression goes to Bunnings as it is; no
	// product need hold every word of it, so none lacks any.
	f.queries = nil
	out = searchTool(t, cs, map[string]any{"query": "(M10 zinc rod) OR (M8 stainless rod)", "location": "3194"})
	if out.PartialMatches || len(out.Products[0].LacksWords) != 0 || len(out.Products[1].LacksWords) != 0 || len(f.queries) != 1 {
		t.Errorf("an expression: %+v, queries %q", out, f.queries)
	}
}

// A pasted product link searches for that item alone, not its words.
func TestSearchProductLink(t *testing.T) {
	ref := referenceRaws(t)
	f := newFakeBunnings(t)
	f.search = func(q, aq string) []bunnings.Raw { return []bunnings.Raw{ref["9100004"]} }
	cs := f.session(t)
	out := searchTool(t, cs, map[string]any{"query": "https://www.bunnings.com.au/example-treated-pine_p9100004", "location": "3194"})
	if len(out.Products) != 1 || len(f.queries) != 1 || !strings.HasPrefix(f.queries[0], " | ") || !strings.Contains(f.queries[0], "9100004") {
		t.Errorf("products %d, queries %q", len(out.Products), f.queries)
	}
	if out.PartialMatches || len(out.Products[0].LacksWords) != 0 {
		t.Errorf("a link has no words to lack: %+v", out.Products[0])
	}

	f.search = func(q, aq string) []bunnings.Raw { return nil }
	out = searchTool(t, cs, map[string]any{"query": "I/N: 9100004", "location": "3194"})
	if !strings.Contains(out.Note, "Item 9100004, from the link, is not sold in person") {
		t.Errorf("note = %q", out.Note)
	}
}
