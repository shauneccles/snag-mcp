package shop

import (
	"slices"
	"strings"
)

// equivalents are names for one thing where Bunnings uses one and a search
// for another misses it or finds it only as a partial match: trade words, and
// the American names and spellings an agent reaches for. Each was probed live
// on 2026-12-13, both the name that failed and the one Bunnings uses ("hose
// bib" found an air hose kit, "garden tap" garden taps); the commit that
// added each says what its probe found.
var equivalents = [][]string{
	// Trade words.
	{"nyloc", "nylon lock"},
	{"zip tie", "cable tie"},
	{"sealant gun", "caulking gun"},
	{"plexiglass", "perspex", "acrylic"},
	// American names.
	{"drywall", "plasterboard"},
	{"lag bolt", "lag screw", "coach screw"},
	{"lumber", "timber"},
	{"pressure treated", "treated"},
	{"2x4 stud", "90x45 framing"},
	{"2x4", "90x45"},
	{"shop vac", "wet and dry vacuum", "workshop vacuum"},
	{"hose bib", "garden tap"},
	{"faucet", "tap"},
	{"kitchen faucet", "kitchen tap", "sink mixer"},
	{"gfci outlet", "gfci", "safety switch", "rcd"},
	{"electrical outlet", "wall outlet", "power outlet", "power point"},
	{"power strip", "powerboard", "power board"},
	{"extension cord", "extension lead"},
	{"electrical tape", "pvc tape"},
	{"light bulb", "bulb", "globe"},
	{"light fixture", "light fitting", "ceiling light"},
	{"smoke detector", "smoke alarm"},
	{"carbon monoxide detector", "co detector", "carbon monoxide alarm"},
	{"window ac unit", "window ac", "window air conditioner"},
	{"ac unit", "air conditioner"},
	{"crown molding", "crown moulding", "cornice"},
	{"baseboard", "skirting board", "skirting", "primed moulding"},
	{"quarter round", "quad"},
	{"sawzall", "reciprocating saw"},
	{"weed whacker", "weed eater", "string trimmer", "whipper snipper", "line trimmer"},
	{"trash can", "garbage can", "bin"},
	{"mailbox", "letterbox"},
	{"rebar", "reinforcing bar", "reo bar"},
	{"propane tank", "propane bottle", "gas bottle", "gas cylinder"},
	{"gas can", "fuel can", "jerry can"},
	{"teflon tape", "ptfe tape", "thread seal tape"},
	{"spackle", "spackling", "spakfilla", "wall filler"},
	{"mineral spirits", "mineral turpentine", "turps"},
	{"denatured alcohol", "methylated spirits"},
	{"box cutter", "utility knife", "snap off knife"},
	{"needle nose", "long nose"},
	{"potting soil", "potting mix"},
	{"bug spray", "insect spray", "insecticide"},
	{"cinder block", "besser block", "concrete block"},
	{"sump pump", "submersible pump"},
	{"space heater", "portable electric heater"},
	{"furnace filter", "return air filter", "air conditioner filter"},
	{"plywood sheet", "plywood"},
	{"osb sheet", "osb"},
	{"drywall sheet", "plasterboard sheet", "plasterboard"},
	{"closet", "wardrobe"},
	{"wrench set", "spanner set"},
	{"allen wrench", "allen key", "hex key"},
	{"wire nut", "screw connector"},
	{"weatherstripping", "weather strip", "weather seal"},
	{"wax ring", "pan connector"},
	{"toilet flapper", "flapper", "cistern washer"},
	// American spellings.
	{"aluminum", "aluminium"},
	{"gray", "grey"},
	{"miter", "mitre"},
	{"molding", "moulding"},
	{"mold", "mould"},
	{"color", "colour"},
	{"fiber", "fibre"},
	{"center", "centre"},
	{"tire", "tyre"},
	{"liter", "litre"},
}

// alsoNamed are more names for a group's thing, by the group's first form,
// that count when a product's name is checked but are not searched for:
// Bunnings ranks wood heaters first for "(fan heater) OR (tower heater)", and
// the right ones for "(space heater) OR (portable electric heater)", whose
// names then say fan heater or tower heater.
var alsoNamed = map[string][]string{
	"space heater": {"fan heater", "tower heater", "panel heater", "convection heater", "bar heater", "oil heater", "oil radiator"},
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
