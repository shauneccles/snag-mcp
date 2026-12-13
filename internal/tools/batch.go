package tools

import (
	"errors"
	"fmt"
	"slices"
	"strings"
)

// maxBatch is how many items one get_product, get_reviews or get_variants
// call takes.
const maxBatch = 10

// batchNote ends the description of each tool that takes item_numbers.
var batchNote = fmt.Sprintf("Several products (up to %d) go in one call as item_numbers: the first comes back at the top "+
	"level and the rest in more_products.", maxBatch)

// itemsArg reads item_number and item_numbers into one list, item_number
// first, without repeats.
func itemsArg(one string, many []string) ([]string, error) {
	var items []string
	for _, s := range append([]string{one}, many...) {
		if strings.TrimSpace(s) == "" {
			continue
		}
		item, err := itemArg(s)
		if err != nil {
			return nil, err
		}
		if !slices.Contains(items, item) {
			items = append(items, item)
		}
	}
	switch {
	case len(items) == 0:
		return nil, fmt.Errorf("item_number or item_numbers is required: the digits from search_products, e.g. 0563516")
	case len(items) > maxBatch:
		return nil, fmt.Errorf("at most %d items in one call; got %d", maxBatch, len(items))
	}
	return items, nil
}

// batch looks each item up in turn with one. A single item behaves as one
// lookup always has; with several, an item not in the range is listed in
// notFound rather than failing the others. The first result comes back on
// its own and the rest in more, so a one-item call keeps its shape, and the
// summaries are joined.
func batch[T any](items []string, one func(item string) (T, string, error)) (first T, more []T, notFound []string, summary string, err error) {
	var lines []string
	for _, item := range items {
		v, s, err := one(item)
		if len(items) > 1 && errors.As(err, new(noProductError)) {
			notFound = append(notFound, item)
			continue
		}
		if err != nil {
			return first, nil, nil, "", err
		}
		if len(lines) == 0 {
			first = v
		} else {
			more = append(more, v)
		}
		lines = append(lines, s)
	}
	if len(lines) == 0 {
		return first, nil, nil, "", fmt.Errorf("none of %s is in the Australian range; check the item numbers with search_products",
			strings.Join(items, ", "))
	}
	if len(notFound) > 0 {
		lines = append(lines, "Not in the Australian range: "+strings.Join(notFound, ", ")+".")
	}
	return first, more, notFound, strings.Join(lines, "\n\n"), nil
}
