package shop

import (
	"fmt"
	"regexp"
	"strings"

	"github.com/kensantoso/snag-mcp/internal/bunnings"
)

// Category is one category a search's matches fall in, with how many.
type Category struct {
	// ID is the category's path, which search_products takes as category.
	ID    string `json:"id"`
	Name  string `json:"name"`
	In    string `json:"in,omitempty"` // the category above it
	Count int    `json:"count"`
}

var categoryPath = regexp.MustCompile(`^\|[a-z0-9-]+(\|[a-z0-9-]+)*\|$`)

// ValidCategory reports whether id is a category path, such as
// "|building-hardware|fasteners-fixings|nuts-bolts|".
func ValidCategory(id string) bool { return categoryPath.MatchString(id) }

// Categories turns the values of the categories facet, which are paths, into
// the most specific categories among them, most matches first, at most n.
func Categories(vals []bunnings.FacetValue, n int) []Category {
	var out []Category
	for _, v := range vals {
		if len(out) == n {
			break
		}
		if !ValidCategory(v.Value) || hasChild(v.Value, vals) {
			continue
		}
		parts := strings.Split(strings.Trim(v.Value, "|"), "|")
		c := Category{ID: v.Value, Name: slugName(parts[len(parts)-1]), Count: v.Count}
		if len(parts) > 1 {
			c.In = slugName(parts[len(parts)-2])
		}
		out = append(out, c)
	}
	return out
}

func hasChild(path string, vals []bunnings.FacetValue) bool {
	for _, w := range vals {
		if w.Value != path && strings.HasPrefix(w.Value, path) {
			return true
		}
	}
	return false
}

func slugName(s string) string { return strings.ReplaceAll(s, "-", " ") }

// CategoryQuery matches items in the category at path or below it.
func CategoryQuery(path string) string { return fmt.Sprintf("@categories==%q", path) }

// LooseQuery is a query matching most of the words: for three or more words,
// all but one of them, in any choice ("(luggage scale) OR (travel scale) OR
// (travel luggage)"), and for two, either. A single word gives "".
func LooseQuery(query string) string {
	ws := strings.Fields(query)
	switch {
	case len(ws) < 2:
		return ""
	case len(ws) == 2 || len(ws) > 6:
		return AnyWordQuery(query)
	}
	groups := make([]string, len(ws))
	for i := range ws {
		groups[i] = "(" + strings.Join(append(append([]string{}, ws[:i]...), ws[i+1:]...), " ") + ")"
	}
	return strings.Join(groups, " OR ")
}

// NamedWith reports whether name has every word of query, in any order and
// case, so a listing counts only what is named as asked, not a partial match.
func NamedWith(name, query string) bool {
	name = strings.ToLower(name)
	ws := strings.Fields(strings.ToLower(query))
	for _, w := range ws {
		if !strings.Contains(name, w) {
			return false
		}
	}
	return len(ws) > 0
}

// sizeWord is a query word that is a size or a quantity: 14mm, 1.75mm, 2.4m,
// 50kg, M8, 90x45, 18V, 500.
var sizeWord = regexp.MustCompile(`(?i)^(m\d+(\.\d+)?|\d+(\.\d+)?(mm|cm|m|kg|g|l|ml|v|w|ah)?|\d+(\.\d+)?(mm|m)?x\d+(\.\d+)?(mm|m)?(x\d+(\.\d+)?(mm|m)?)?)$`)

// StripSizes splits the size words out of a query: what is left, and the
// sizes dropped. A query that is only sizes is left as it is.
func StripSizes(query string) (rest string, dropped []string) {
	var keep []string
	for _, w := range strings.Fields(query) {
		if sizeWord.MatchString(w) {
			dropped = append(dropped, w)
		} else {
			keep = append(keep, w)
		}
	}
	if len(keep) == 0 {
		return query, nil
	}
	return strings.Join(keep, " "), dropped
}
