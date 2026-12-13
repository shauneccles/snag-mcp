package shop

import (
	"fmt"
	"regexp"
	"strings"
	"unicode"

	"github.com/kensantoso/snag-mcp/internal/bunnings"
)

// Alternative is something a store has in stock that may stand in for a list
// line it cannot fill.
type Alternative struct {
	ItemNumber string   `json:"item_number"`
	Name       string   `json:"name"`
	Price      *float64 `json:"price,omitempty"` // at that store
	// Why is other_size (the same product in another size or pack) or
	// similar (the same category, named alike).
	Why string `json:"why"`
}

// NeedsAlternative reports whether a line's status means the store cannot
// fill it from the shelf.
func NeedsAlternative(status string) bool {
	return status == OutOfStock || status == Short || status == NotSoldHere
}

var baseProduct = regexp.MustCompile(`^[A-Za-z0-9_-]{1,40}$`)

// BaseProductQuery matches every item sold as a size of the same product as
// base (each length of one timber profile); ok is false for no base product.
func BaseProductQuery(base string) (string, bool) {
	if !baseProduct.MatchString(base) {
		return "", false
	}
	return fmt.Sprintf("@baseproduct==(%q)", base), true
}

// LeafCategory is the most specific of an item's category paths.
func LeafCategory(paths []string) string {
	leaf := ""
	for _, p := range paths {
		if ValidCategory(p) && strings.Count(p, "|") > strings.Count(leaf, "|") {
			leaf = p
		}
	}
	return leaf
}

// AlternativesQuery is a search for what st has in stock that could stand in
// for r: the same base product, or r's most specific category, ranked by the
// words of r's name, sizes included so the same size ranks first. ok is
// false when r has neither to search by.
func AlternativesQuery(r bunnings.Raw, st Store) (q, aq string, ok bool) {
	var or []string
	if b, ok := BaseProductQuery(r.Str("baseproduct")); ok {
		or = append(or, b)
	}
	if c := LeafCategory(r.Strs("categories")); c != "" {
		or = append(or, CategoryQuery(c))
	}
	if len(or) == 0 {
		return "", "", false
	}
	words := nameWords(r.Str("name"), r.Str("brandname"))
	q = words
	if any := AnyWordQuery(words); any != "" {
		q = any
	}
	aq = fmt.Sprintf("%s AND @storeswithstock==(%s) AND NOT @itemnumber==(%s) AND (%s)",
		AvailabilityQuery([]Store{st}), st.ID, r.Str("itemnumber"), strings.Join(or, " OR "))
	return q, aq, true
}

// nameWords are the words of a product name without its brand or
// punctuation, for searching by what the thing is.
func nameWords(name, brand string) string {
	var ws []string
	for _, w := range strings.FieldsFunc(name, func(c rune) bool { return !unicode.IsLetter(c) && !unicode.IsDigit(c) && c != '.' }) {
		if !strings.EqualFold(w, brand) && !strings.Contains(strings.ToLower(brand), strings.ToLower(w)) {
			ws = append(ws, w)
		}
	}
	return strings.Join(ws, " ")
}

// Alternatives turns the hits of AlternativesQuery for r into at most n
// alternatives sold in person at st, priced there.
func Alternatives(hits []bunnings.Raw, r bunnings.Raw, st Store, n int) []Alternative {
	var out []Alternative
	base := r.Str("baseproduct")
	for _, h := range hits {
		if len(out) == n {
			break
		}
		os := Offers(h, []Store{st})
		if len(os) == 0 || h.Str("itemnumber") == r.Str("itemnumber") {
			continue
		}
		a := Alternative{ItemNumber: h.Str("itemnumber"), Name: strings.TrimSpace(h.Str("name")), Why: "similar"}
		if base != "" && h.Str("baseproduct") == base {
			a.Why = "other_size"
		}
		p := os[0].Price
		a.Price = &p
		out = append(out, a)
	}
	return out
}
