package tools

import (
	"context"
	"fmt"
	"strings"

	"github.com/kensantoso/snag-mcp/internal/bunnings"
	"github.com/kensantoso/snag-mcp/internal/geo"
	"github.com/kensantoso/snag-mcp/internal/shop"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// ---------- set_location ----------

type setLocationIn struct {
	PostcodeOrSuburb string `json:"postcode_or_suburb" jsonschema:"The user's Australian postcode or suburb as they gave it, e.g. '3194', 'Mentone' or 'Richmond VIC'. Add the state when a suburb name exists in several states."`
	PreferredStore   string `json:"preferred_store,omitempty" jsonschema:"The store the user says they shop at, by id or name, which check_list then uses when no store is named. 'none' forgets it. Omit to keep the saved one. Only when the user says which store; never pick one for them."`
}

type setLocationOut struct {
	Location        string       `json:"location"`
	Postcode        string       `json:"postcode"`
	State           string       `json:"state"`
	StoresWithin50  int          `json:"stores_within_50_km"`
	NearestStores   []shop.Store `json:"nearest_stores"`
	SavedTo         string       `json:"saved_to"`
	Attribution     string       `json:"attribution"`
	NoStoreNearNote string       `json:"note,omitempty"`
	PreferredStore  *StoreRef    `json:"preferred_store,omitempty"`
}

func registerSetLocation(s *mcp.Server, d *Deps) {
	addTool(s, &mcp.Tool{
		Name:        "set_location",
		Title:       "Set location and store",
		Annotations: settings(),
		Description: "Save the user's location (an Australian postcode or suburb) so every other tool finds stores near it. " +
			"Call this when the user tells you where they are, or when another tool reports the location is not set. " +
			"Ask the user; never guess a location. It is remembered across sessions, and any tool's `location` argument " +
			"overrides it for one call without changing it. " +
			"It also saves the store the user says they shop at (preferred_store), which check_list uses when no store is named; " +
			"to change only that, pass the saved location again.",
	}, func(ctx context.Context, req *mcp.CallToolRequest, in setLocationIn) (*mcp.CallToolResult, setLocationOut, error) {
		p, err := geo.Resolve(in.PostcodeOrSuburb)
		if err != nil {
			return nil, setLocationOut{}, err
		}
		if err := d.SaveLocation(p); err != nil {
			return nil, setLocationOut{}, fmt.Errorf("could not save location: %w", err)
		}
		a, err := d.around(ctx, p, defaultRadiusKM)
		if err != nil {
			return nil, setLocationOut{}, err
		}
		switch want := strings.TrimSpace(in.PreferredStore); {
		case strings.EqualFold(want, "none"):
			if err := d.SaveStore(nil); err != nil {
				return nil, setLocationOut{}, fmt.Errorf("could not forget the preferred store: %w", err)
			}
		case want != "":
			s, err := d.findStore(ctx, a, want)
			if err != nil {
				return nil, setLocationOut{}, err
			}
			if err := d.SaveStore(&StoreRef{ID: s.ID, Name: s.Name}); err != nil {
				return nil, setLocationOut{}, fmt.Errorf("could not save the preferred store: %w", err)
			}
		}
		out := setLocationOut{
			Location: p.Label(), Postcode: p.Postcode, State: p.State,
			StoresWithin50: len(a.stores), SavedTo: d.ConfigPath, Attribution: geo.Attribution,
			NearestStores: a.stores[:min(5, len(a.stores))],
		}
		summary := fmt.Sprintf("Location saved: %s. %s within 50 km", p.Label(), plural(len(a.stores), "Bunnings store"))
		if len(a.stores) > 0 {
			summary += fmt.Sprintf("; nearest is %s (%.1f km).", a.stores[0].Name, a.stores[0].DistanceKM)
		} else {
			out.NoStoreNearNote = a.cov.Note
			summary += ". " + a.cov.Note
		}
		if s := d.SavedStore(); s != nil {
			out.PreferredStore = s
			summary += fmt.Sprintf(" Preferred store: %s (%s).", s.Name, s.ID)
		}
		return textAndJSON(summary, out), out, nil
	})
}

// ---------- search_products ----------

type searchIn struct {
	Query     string  `json:"query,omitempty" jsonschema:"What to look for, in shop words: 'masonry drill bit 10mm', '90x45 treated pine', 'decking screws'; or a barcode (12-14 digits) scanned from a product the user has. May be empty when category is given."`
	Location  string  `json:"location,omitempty" jsonschema:"Postcode or suburb for this search only. Omit to use the saved location."`
	RadiusKM  float64 `json:"radius_km,omitempty" jsonschema:"How far to look for stores, in km. Default 50. Widen only after asking the user."`
	Limit     int     `json:"limit,omitempty" jsonschema:"Maximum products to return. Default 10, at most 25."`
	Brand     string  `json:"brand,omitempty" jsonschema:"Only this brand, as the user says it: 'smartex', 'SharkBite', 'full boar'. Use it whenever the user names a brand or a fitting system (push-fit systems do not mix). Matched to Bunnings' spelling; the brand need not be repeated in query."`
	Treatment string  `json:"treatment,omitempty" jsonschema:"Timber only: 'untreated', a hazard level ('H2', 'H3', 'H4', 'H5') or a preservative ('CCA', 'Micropro', 'Tanalith E')"`
	Grade     string  `json:"grade,omitempty" jsonschema:"Timber only: structural grade, e.g. 'MGP10', 'MGP12', 'F7', 'F17'"`
	Species   string  `json:"species,omitempty" jsonschema:"Timber only: species, e.g. 'pine', 'merbau', 'spotted gum'"`
	Category  string  `json:"category,omitempty" jsonschema:"Only this category: an id from a previous result's categories, e.g. '|building-hardware|fasteners-fixings|nuts-bolts|nuts|'. With a category, query may be empty, to list what the category sells nearby."`
}

type storePrice struct {
	StoreID    string  `json:"store_id"`
	Name       string  `json:"name"`
	DistanceKM float64 `json:"distance_km"`
	Price      float64 `json:"price"`
}

type unitPrice struct {
	Price float64 `json:"price"`
	Per   string  `json:"per,omitempty"`
}

type promotion struct {
	Campaign string `json:"campaign"`
	Ends     string `json:"ends,omitempty"`
}

type productHit struct {
	ItemNumber    string       `json:"item_number"`
	Name          string       `json:"name"`
	Brand         string       `json:"brand,omitempty"`
	PriceMin      float64      `json:"price_min"`
	PriceMax      float64      `json:"price_max"`
	StoresSelling int          `json:"stores_selling"`
	NearestStores []storePrice `json:"nearest_stores"`
	// PreferredStore is the price at the user's saved store, when it sells
	// the product; absent when it does not, or none is saved.
	PreferredStore *storePrice `json:"preferred_store,omitempty"`
	Rating         *float64    `json:"rating,omitempty"`
	RatingCount    int         `json:"rating_count,omitempty"`
	UnitPrice      *unitPrice  `json:"unit_price,omitempty"`
	Promotion      *promotion  `json:"promotion,omitempty"`
	// Timber is the treatment, grade, species and uses, as published.
	Timber *shop.Timber `json:"timber,omitempty"`
	// LacksWords is the words of the query neither the name nor the
	// categories hold: a partial match, such as the right rod in another
	// finish.
	LacksWords []string `json:"lacks_words,omitempty"`
	URL        string   `json:"url"`
	categories []string
}

type searchOut struct {
	Query    string       `json:"query"`
	Products []productHit `json:"products"`
	// PartialMatches: every product found lacks some word of the query.
	PartialMatches bool `json:"partial_matches,omitempty"`
	// Matches is how many products Bunnings matched before the nearby filter;
	// ExcludedNotNearby how many of the ones examined were dropped by it.
	Matches           int      `json:"bunnings_matches"`
	ExcludedNotNearby int      `json:"excluded_not_sold_nearby"`
	Coverage          Coverage `json:"coverage"`
	// Brand filter: the brands the user's spelling matched, and when it
	// matched none, near spellings and the brands that do have matches.
	BrandsMatched    []string              `json:"brands_matched,omitempty"`
	BrandSuggestions []string              `json:"brand_suggestions,omitempty"`
	BrandsForQuery   []bunnings.FacetValue `json:"brands_for_query,omitempty"`
	// MatchedAnyWord is set when no product had every word of the query and
	// the results match only some of them.
	MatchedAnyWord bool `json:"matched_any_word,omitempty"`
	// PreferredStore is the user's saved store, when the search is for the
	// saved location.
	PreferredStore *StoreRef `json:"preferred_store,omitempty"`
	// FiltersMatched are the published values each timber filter matched;
	// FilterValues, when one matched none, are the values sold nearby.
	FiltersMatched map[string][]string              `json:"filters_matched,omitempty"`
	FilterValues   map[string][]bunnings.FacetValue `json:"filter_values,omitempty"`
	// Categories are the categories the matches fall in, most matches first.
	Categories []shop.Category `json:"categories,omitempty"`
	// DroppedWords are the sizes left out when nothing matched with them.
	DroppedWords []string `json:"dropped_words,omitempty"`
	// ListedNotNearby, when nothing matched, counts the products Bunnings
	// lists for the words that are not sold in person nearby.
	ListedNotNearby *int `json:"listed_not_nearby,omitempty"`
	// ListedExamples name a few of those listed products.
	ListedExamples []string `json:"listed_examples,omitempty"`
	// Barcode is set when the query was a barcode, which was looked up as one.
	Barcode string `json:"barcode,omitempty"`
	Note    string `json:"note,omitempty"`
}

func registerSearchProducts(s *mcp.Server, d *Deps) {
	addTool(s, &mcp.Tool{
		Name:        "search_products",
		Title:       "Find products sold nearby",
		Annotations: lookup(),
		Description: "Search Bunnings for products the user can actually buy in person near them. " +
			"Only items sold In-Store or Click & Collect at a store within radius_km of the user's location are returned; " +
			"marketplace and delivery-only listings never are. Each result has the item_number the other tools need, " +
			"the price range across nearby stores that sell it, how many sell it and the nearest few with prices, " +
			"and the price at the user's saved preferred store (`preferred_store`) when one is saved and sells it. " +
			"That store is the user's choice: plan for it, not for whichever store is nearest. " +
			"Use it before suggesting any product, and run several narrower searches rather than one broad one. " +
			"A query of 12-14 digits is read as a barcode (from a phone scan of a product the user has) and finds that product. " +
			"Pass `brand` when the user names a brand or system; if it matches nothing, the result lists near spellings and the " +
			"brands that do match the query, so you can correct it or tell the user. " +
			"For timber, `treatment`, `grade` and `species` filter on Bunnings' own timber fields, and each hit's `timber` " +
			"gives them as published. Treatment names vary: a product naming only its preservative ('Tanalith E') is not " +
			"matched by a hazard level, so when an H-level search finds little, try the preservative too and check the product. " +
			"A filter matching nothing lists the values sold nearby in filter_values. " +
			"`categories` gives the categories the matches fall in, with counts. When they are not what was meant (a 'hanging scale' " +
			"search landing in picture-hanging hooks), pass the right one's id as `category` to search within it, or with an empty " +
			"query to list it. When nothing matches every word, the search retries once without the sizes (`dropped_words`: check " +
			"each name's size, as the size asked for may not be sold). When still nothing matches, `listed_not_nearby` says whether " +
			"Bunnings lists the words at all; when it lists none, the search retries on most of the words (`matched_any_word`). " +
			"When every product lacks a word of the query (each one's `lacks_words`, with `partial_matches` set), the note says whether " +
			"Bunnings names one with every word at all. A pasted Bunnings product link searches for that item. " +
			"Read the note before rephrasing: it says when the thing is not sold in person nearby, which more searches will not change. " +
			"Prices differ by store and region, so quote them as 'from $x near you'.",
	}, func(ctx context.Context, req *mcp.CallToolRequest, in searchIn) (*mcp.CallToolResult, searchOut, error) {
		in.Category = strings.TrimSpace(in.Category)
		if strings.TrimSpace(in.Query) == "" && in.Category == "" {
			return nil, searchOut{}, fmt.Errorf("query is required, unless category is given")
		}
		if in.Category != "" && !shop.ValidCategory(in.Category) {
			return nil, searchOut{}, fmt.Errorf("category takes an id from a result's categories, such as "+
				"|building-hardware|fasteners-fixings|nuts-bolts|nuts|, which starts and ends with |; got %q", in.Category)
		}
		limit := in.Limit
		if limit <= 0 {
			limit = 10
		}
		limit = min(limit, 25)
		a, err := d.nearby(ctx, req, in.Location, in.RadiusKM)
		if err != nil {
			return nil, searchOut{}, err
		}
		pref := d.preferredFor(in.Location)
		out := searchOut{Query: in.Query, Products: []productHit{}, Coverage: a.cov, PreferredStore: pref}
		if len(a.stores) == 0 {
			return textAndJSON(a.cov.Note, out), out, nil
		}
		stores := a.searchStores()
		out.Coverage.StoresCovered = len(stores)
		query, aq := in.Query, shop.AvailabilityQuery(stores)
		fields := shop.SearchFields(stores, a.region)
		code, byBarcode := shop.Barcode(in.Query)
		if byBarcode {
			query, out.Barcode = "", code
			aq += " AND " + shop.BarcodeQuery(code)
			fields = append(fields, "barcodes")
		}
		// A pasted product link or shelf label is that one item; bare digits
		// are words (a size, a model number) or a barcode.
		linked, byLink := "", false
		if !byBarcode && !bunnings.ValidItemNumber(strings.TrimSpace(in.Query)) {
			linked, byLink = bunnings.ItemNumberIn(in.Query)
		}
		if byLink {
			query = ""
			aq += " AND " + shop.ItemsQuery([]string{linked})
		}
		exact := byBarcode || byLink
		inCategory := ""
		if in.Category != "" {
			inCategory = " AND " + shop.CategoryQuery(in.Category)
		}
		aq += inCategory
		search := func(q string) (*bunnings.SearchResult, error) {
			return d.API.Search(ctx, bunnings.SearchRequest{
				Query: shop.WithEquivalents(q), AQ: aq, Fields: fields,
				Store: stores[0].ID, Region: a.region,
				// Over-fetch: the server-side filter is a first cut, and
				// anything failing the full rule here is dropped.
				Count: min(limit*2+5, 50),
				Facet: "@categories", FacetMax: 20,
			})
		}
		// brandsFor reports which brands do match the query nearby, so a
		// wrong or empty brand can be corrected rather than guessed at.
		brandsFor := func() {
			if r, err := d.API.Search(ctx, bunnings.SearchRequest{
				Query: in.Query, AQ: shop.AvailabilityQuery(stores), Store: stores[0].ID, Region: a.region,
				Count: 0, Facet: "@brandname", FacetMax: 15,
			}); err == nil {
				out.BrandsForQuery = r.Facet
			}
		}

		if strings.TrimSpace(in.Brand) != "" && !exact {
			all, err := d.brandsNear(ctx, stores, a.region)
			if err != nil {
				return nil, searchOut{}, err
			}
			matched, suggest := shop.MatchBrands(in.Brand, all)
			if len(matched) == 0 {
				out.BrandSuggestions = suggest
				brandsFor()
				out.Note = fmt.Sprintf("No brand like %q is sold in person within %.0f km. See brand_suggestions for near spellings "+
					"and brands_for_query for the brands that match the query; retry with one, or ask the user.", in.Brand, a.radius)
				return textAndJSON(out.Note+brandLine(out), out), out, nil
			}
			out.BrandsMatched = matched
			aq += " AND " + shop.BrandQuery(matched)
			query = shop.StripBrand(query, append([]string{in.Brand}, matched...)...)
		}

		wants := map[string]string{"treatment": in.Treatment, "grade": in.Grade, "species": in.Species}
		for _, f := range shop.TimberAttrs {
			want := strings.TrimSpace(wants[f.Arg])
			if want == "" {
				continue
			}
			vals, err := d.facetNear(ctx, "@"+f.Field, 500, stores, a.region)
			if err != nil {
				return nil, searchOut{}, err
			}
			matched := shop.MatchAttr(want, facetNames(vals))
			if len(matched) == 0 {
				near := vals[:min(20, len(vals))]
				out.FilterValues = map[string][]bunnings.FacetValue{f.Arg: near}
				out.Note = fmt.Sprintf("No timber sold in person within %.0f km has a %s like %q. filter_values lists the %s values "+
					"that are sold nearby; retry with one, or without the filter.", a.radius, f.Arg, want, f.Arg)
				summary := out.Note
				if len(near) > 0 {
					summary += "\nValues nearby: " + facetList(near)
				}
				return textAndJSON(summary, out), out, nil
			}
			if out.FiltersMatched == nil {
				out.FiltersMatched = map[string][]string{}
			}
			out.FiltersMatched[f.Arg] = matched
			aq += " AND " + shop.AttrQuery(f.Field, matched)
		}

		res, err := search(query)
		if err != nil {
			return nil, searchOut{}, err
		}
		qualify := func(res *bunnings.SearchResult) {
			out.Matches = res.Total
			out.ExcludedNotNearby = 0
			for _, r := range res.Results {
				if byBarcode && !shop.HasBarcode(r, code) {
					continue
				}
				offers := shop.Offers(r, stores)
				if len(offers) == 0 {
					out.ExcludedNotNearby++
					continue
				}
				if len(out.Products) < limit {
					out.Products = append(out.Products, hit(r, offers, pref))
				}
			}
			out.Categories = shop.Categories(res.Facet, 6)
		}
		qualify(res)
		// Every word of a query often matches nothing because the store names
		// things its own way: a size it does not stock, or "16 x 15mm" rather
		// than "16mm". One retry without the sizes, flagged as such.
		rest, dropped := shop.StripSizes(query)
		if len(out.Products) == 0 && !exact {
			if len(dropped) > 0 {
				if res, err := search(rest); err == nil {
					qualify(res)
					if len(out.Products) > 0 {
						out.DroppedWords = dropped
					}
				}
			}
		}
		// Still nothing: whether Bunnings lists the words (without sizes) at
		// all says if more searching could help. Listed but not sold nearby
		// is the answer.
		listedCheck := func(words string) {
			if r, err := d.API.Search(ctx, bunnings.SearchRequest{
				Query: shop.WithEquivalents(words), AQ: shop.ListedQuery + inCategory, Fields: []string{"name", "categories"}, Store: stores[0].ID, Region: a.region, Count: 50,
			}); err == nil {
				// Partial matches are counted too: only a name with every
				// word is the thing asked for.
				n := 0
				for _, x := range r.Results {
					if name := x.Str("name"); shop.NamedWith(shop.WithCategories(name, x.Strs("categories")), words) {
						n++
						if len(out.ListedExamples) < 3 {
							out.ListedExamples = append(out.ListedExamples, name)
						}
					}
				}
				out.ListedNotNearby = &n
			}
		}
		if len(out.Products) == 0 && !exact && len(out.BrandsMatched) == 0 && strings.TrimSpace(rest) != "" {
			listedCheck(rest)
		}
		// Within one brand, any word: the brand names things its own way.
		// Otherwise, when Bunnings lists nothing with every word, most of
		// the words. Either is flagged as such.
		if len(out.Products) == 0 && !exact && (out.ListedNotNearby == nil || *out.ListedNotNearby == 0) {
			loose := shop.LooseQuery(query)
			if len(out.BrandsMatched) > 0 {
				loose = shop.AnyWordQuery(query)
			}
			if loose != "" {
				if res, err := search(loose); err == nil {
					qualify(res)
					out.MatchedAnyWord = len(out.Products) > 0
				}
			}
		}
		// Bunnings matches part of a query too, so a full page can hold no
		// product with every word: the M8 rod in another finish, the zinc rod
		// in another size. Each says what it lacks, and whether Bunnings
		// lists one with every word at all says if more searching could help.
		// A query written as an expression ("(a) OR (b)") goes to Bunnings as it
		// is, and no one product need hold all its words.
		if !exact && strings.TrimSpace(query) != "" && !strings.ContainsAny(query, "()") && len(out.Products) > 0 {
			partial := true
			for i := range out.Products {
				p := &out.Products[i]
				p.LacksWords = shop.LacksWords(shop.WithCategories(p.Name, p.categories), query)
				partial = partial && len(p.LacksWords) > 0
			}
			if partial && len(out.DroppedWords) == 0 && !out.MatchedAnyWord && len(out.BrandsMatched) == 0 {
				out.PartialMatches = true
				listedCheck(query)
			}
		}

		summary := fmt.Sprintf("%s for %q sold in person within %.0f km of %s (%s checked).",
			plural(len(out.Products), "product"), searchLabel(in), a.radius, a.place.Label(), plural(len(stores), "store"))
		if len(out.BrandsMatched) > 0 {
			summary += " Brand: " + strings.Join(out.BrandsMatched, ", ") + "."
		}
		for _, f := range shop.TimberAttrs {
			if m := out.FiltersMatched[f.Arg]; len(m) > 0 {
				summary += fmt.Sprintf(" %s: %s.", strings.ToUpper(f.Arg[:1])+f.Arg[1:], strings.Join(m, ", "))
			}
		}
		if pref != nil {
			summary += " The user's store is " + pref.Name + "."
		}
		switch {
		case len(out.Products) == 0 && byLink:
			out.Note = fmt.Sprintf("Item %s, from the link, is not sold in person within %.0f km. get_product gives its details, "+
				"and whether it is sold online.", linked, a.radius)
			summary += " " + out.Note
		case len(out.Products) == 0 && byBarcode:
			out.Note = fmt.Sprintf("No product with barcode %s is sold in person within %.0f km. Bunnings does not list every "+
				"barcode a product has carried, so ask the user what the product is and search by name.", code, a.radius)
			summary += " " + out.Note
		case len(out.Products) == 0 && len(out.BrandsMatched) > 0:
			brandsFor()
			out.Note = fmt.Sprintf("Nothing from %s matching the query is sold in a store within the radius. brands_for_query lists "+
				"the brands that do match; do not substitute one without telling the user, as fitting systems do not mix.",
				strings.Join(out.BrandsMatched, ", "))
			summary += " " + out.Note + brandLine(out)
		case len(out.Products) == 0 && out.ListedNotNearby != nil && *out.ListedNotNearby > 0:
			out.Note = listedNotNearby(out, rest, a.radius) + "Tell the user, or look for something else that does the job in the " +
				"categories of a broader search; ask before widening radius_km."
			summary += " " + out.Note + "\nListed: " + strings.Join(out.ListedExamples, "; ")
		case len(out.Products) == 0 && out.ListedNotNearby != nil:
			out.Note = "Bunnings lists nothing named with these words, even without the sizes. Check the spelling, or search a " +
				"shorter, more general name for the thing, then narrow it with one of the categories that search gives."
			summary += " " + out.Note
		case len(out.Products) == 0:
			out.Note = "Nothing matching is sold in a store within the radius. Try other words, or ask the user before widening radius_km."
			summary += " " + out.Note
		case len(out.DroppedWords) > 0:
			out.Note = fmt.Sprintf("Nothing sold nearby matched with %s; these match the other words. Check each name's size: "+
				"the size asked for may not be sold nearby, so offer the nearest and say so.", strings.Join(out.DroppedWords, " "))
			summary += " " + out.Note
		case out.PartialMatches && out.ListedNotNearby != nil && *out.ListedNotNearby > 0:
			out.Note = "Each of these lacks a word of the query (lacks_words). " + listedNotNearby(out, query, a.radius) +
				"Offer one of these only where what it lacks does not matter to the job, saying what it lacks, or tell the user."
			summary += " " + out.Note + "\nListed: " + strings.Join(out.ListedExamples, "; ")
		case out.PartialMatches:
			out.Note = "Each of these lacks a word of the query (lacks_words), and Bunnings lists nothing named with every word. " +
				"Offer one only where what it lacks does not matter to the job (a finish, a size written another way: 1.2m, not " +
				"1m), and say what it lacks; otherwise tell the user it is not sold, or search in the right category."
			summary += " " + out.Note
		case out.MatchedAnyWord:
			out.Note = "No product had every word of the query; these match some of the words. Check each one fits the need, " +
				"and see categories for where they are."
			if out.ListedNotNearby != nil {
				out.Note = "Bunnings lists nothing named with every word of the query, so check its spelling. " + out.Note
			}
			summary += " " + out.Note
		}
		if len(out.Categories) > 0 {
			summary += "\nCategories: " + categoryLine(out.Categories) + ". Pass one's id as category to search within it."
		}
		for _, p := range out.Products {
			summary += fmt.Sprintf("\n- %s %s: %s at %s", p.ItemNumber, p.Name, priceRange(p.PriceMin, p.PriceMax), plural(p.StoresSelling, "store"))
			switch {
			case p.PreferredStore != nil:
				summary += fmt.Sprintf("; $%.2f at %s", p.PreferredStore.Price, p.PreferredStore.Name)
			case pref != nil:
				summary += "; not at " + pref.Name
			}
			if len(p.LacksWords) > 0 {
				summary += " (lacks " + strings.Join(p.LacksWords, ", ") + ")"
			}
			if t := p.Timber; t != nil {
				var ts []string
				for _, s := range []string{t.Treatment, t.Grade} {
					if s != "" {
						ts = append(ts, s)
					}
				}
				if len(ts) > 0 {
					summary += " [" + strings.Join(ts, ", ") + "]"
				}
			}
		}
		return textAndJSON(summary, out), out, nil
	})
}

func hit(r bunnings.Raw, offers []shop.Offer, pref *StoreRef) productHit {
	h := productHit{
		ItemNumber: r.Str("itemnumber"), Name: strings.TrimSpace(r.Str("name")), Brand: r.Str("brandname"),
		StoresSelling: len(offers), URL: shop.URL(r), PriceMin: offers[0].Price, PriceMax: offers[0].Price,
	}
	h.categories = r.Strs("categories")
	for _, o := range offers {
		h.PriceMin, h.PriceMax = min(h.PriceMin, o.Price), max(h.PriceMax, o.Price)
	}
	for _, o := range offers[:min(3, len(offers))] {
		h.NearestStores = append(h.NearestStores, storePrice{o.Store.ID, o.Store.Name, o.Store.DistanceKM, o.Price})
	}
	for _, o := range offers {
		if pref != nil && o.Store.ID == pref.ID {
			h.PreferredStore = &storePrice{o.Store.ID, o.Store.Name, o.Store.DistanceKM, o.Price}
		}
	}
	if rc, ok := r.Num("ratingcount"); ok && rc > 0 {
		h.RatingCount = int(rc)
		if v, ok := r.Num("rating"); ok {
			v = round2(v)
			h.Rating = &v
		}
	}
	h.UnitPrice = unitPriceOf(r, offers[0])
	h.Timber = shop.TimberOf(r)
	if c := r.Str("promotionalcampaign"); c != "" {
		h.Promotion = &promotion{Campaign: c, Ends: r.Str("promotionalcampaignend")}
	}
	return h
}

func unitPriceOf(r bunnings.Raw, o shop.Offer) *unitPrice {
	if o.UnitPrice <= 0 {
		return nil
	}
	return &unitPrice{Price: o.UnitPrice, Per: r.Str("comparisonunitofmeasure")}
}

func priceRange(lo, hi float64) string {
	if lo == hi {
		return fmt.Sprintf("$%.2f", lo)
	}
	return fmt.Sprintf("$%.2f-$%.2f", lo, hi)
}

func plural(n int, noun string) string {
	if n == 1 {
		return "1 " + noun
	}
	return fmt.Sprintf("%d %ss", n, noun)
}

func brandLine(out searchOut) string {
	var s string
	if len(out.BrandSuggestions) > 0 {
		s += "\nDid you mean: " + strings.Join(out.BrandSuggestions, ", ")
	}
	if len(out.BrandsForQuery) > 0 {
		s += "\nBrands matching the query nearby: " + facetList(out.BrandsForQuery)
	}
	return s
}

// facetNames are a facet's values without their counts.
func facetNames(vals []bunnings.FacetValue) []string {
	out := make([]string, len(vals))
	for i, v := range vals {
		out[i] = v.Value
	}
	return out
}

// facetList is a facet's values with their counts, for a summary:
// "H3 (12), H4 (7)".
func facetList(vals []bunnings.FacetValue) string {
	s := make([]string, len(vals))
	for i, v := range vals {
		s[i] = fmt.Sprintf("%s (%d)", v.Value, v.Count)
	}
	return strings.Join(s, ", ")
}

// searchLabel names what was searched for in the summary.
func searchLabel(in searchIn) string {
	switch {
	case strings.TrimSpace(in.Query) == "":
		return "everything in " + in.Category
	case in.Category != "":
		return in.Query + " in " + in.Category
	}
	return in.Query
}

// categoryLine lists categories with their counts and ids.
func categoryLine(cs []shop.Category) string {
	parts := make([]string, len(cs))
	for i, c := range cs {
		parts[i] = fmt.Sprintf("%s (%d, %s)", c.Name, c.Count, c.ID)
	}
	return strings.Join(parts, "; ")
}

// listedNotNearby says that Bunnings lists products named with every one of
// words, none of them sold in person nearby, and that searching again will
// not change it.
func listedNotNearby(out searchOut, words string, radius float64) string {
	return fmt.Sprintf("Bunnings lists %s named with every word of %q (listed_examples), but none is sold in person within "+
		"%.0f km: they are online, marketplace or other regions only. More searches for the same name will not change that. ",
		plural(*out.ListedNotNearby, "product"), words, radius)
}
