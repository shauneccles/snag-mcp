package shop

import (
	"slices"
	"strings"
)

// equivalents are names for one thing where Bunnings uses one and a search
// for another misses it or finds it only as a partial match: trade words and
// the American names an agent reaches for. Each was probed live on 2026-12-13
// ("M8 nyloc nut" found wing nuts; "lag bolt" a gate bolt; "zip ties" cable
// ties without the word zip).
var equivalents = [][]string{
	{"nyloc", "nylon lock"},
	{"drywall", "plasterboard"},
	{"lag bolt", "lag screw", "coach screw"},
	{"zip tie", "cable tie"},
	{"sealant gun", "caulking gun"},
	{"sawhorse", "saw horse"},
	{"shop vac", "wet and dry vacuum", "workshop vacuum"},
	{"plexiglass", "perspex", "acrylic"},
	{"lumber", "timber"},
}

// equivalentAt is the group whose form the query words starting at i spell,
// and how many words that form has; n is 0 when none does. The last word
// may be plural ("zip ties").
func equivalentAt(ws []string, i int) (group []string, n int) {
	for _, g := range equivalents {
		for _, form := range g {
			fw := strings.Fields(form)
			if i+len(fw) > len(ws) {
				continue
			}
			if slices.EqualFunc(fw, ws[i:i+len(fw)], func(f, w string) bool {
				w = strings.ToLower(w)
				return w == f || w == f+"s" || w == f+"es"
			}) && len(fw) > n {
				group, n = g, len(fw)
			}
		}
	}
	return group, n
}

// WithEquivalents is a query with each name that has equivalents replaced by
// all of them, so a search for "M8 nyloc nut" also finds "Nylon Lock Nut":
// "M8 (nyloc OR (nylon lock)) nut". A query that is already an expression
// (it holds parentheses) is left alone.
func WithEquivalents(query string) string {
	if strings.ContainsAny(query, "()") {
		return query
	}
	ws := strings.Fields(query)
	var out []string
	for i := 0; i < len(ws); {
		g, n := equivalentAt(ws, i)
		if n == 0 {
			out = append(out, ws[i])
			i++
			continue
		}
		forms := make([]string, len(g))
		for j, f := range g {
			forms[j] = "(" + f + ")"
		}
		out = append(out, "("+strings.Join(forms, " OR ")+")")
		i += n
	}
	return strings.Join(out, " ")
}

// fillerWords are query words a name need not hold: Bunnings writes "Wet &
// Dry", and a search ignores these anyway.
var fillerWords = []string{"a", "an", "and", "the", "for", "with", "of", "&"}

// namedForm is whether a lower-case name holds every word of a form.
func namedForm(name, form string) bool {
	for _, w := range strings.Fields(form) {
		if !named(name, w) && !slices.Contains(fillerWords, w) {
			return false
		}
	}
	return true
}
