package tools

import (
	"cmp"
	"context"
	"fmt"
	"regexp"
	"slices"
	"strings"

	"github.com/kensantoso/snag-mcp/internal/bunnings"
	"github.com/kensantoso/snag-mcp/internal/shop"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

var baseProductRE = regexp.MustCompile(`^[A-Za-z0-9_-]{1,40}$`)

// variantsOf finds every item Bunnings sells as a size of the same product
// as item (each length of one timber profile, each volume of one paint), with
// fields for the stores: one search for the item's base product, one for
// its variants. An item with no base product is its own only variant.
func (d *Deps) variantsOf(ctx context.Context, item string, stores []shop.Store, region string) ([]bunnings.Raw, error) {
	res, err := d.API.Search(ctx, bunnings.SearchRequest{
		AQ: shop.ItemsQuery([]string{item}), Fields: []string{"itemnumber", "baseproduct"},
		Store: stores[0].ID, Region: region, Count: 1,
	})
	if err != nil {
		return nil, err
	}
	if len(res.Results) == 0 {
		return nil, errNoProduct(item)
	}
	aq := shop.ItemsQuery([]string{item})
	if base := res.Results[0].Str("baseproduct"); baseProductRE.MatchString(base) {
		aq = fmt.Sprintf("@baseproduct==(%q)", base)
	}
	res, err = d.API.Search(ctx, bunnings.SearchRequest{
		AQ: aq, Fields: append(shop.SearchFields(stores, region), "baseproduct"),
		Store: stores[0].ID, Region: region, Count: 50,
	})
	if err != nil {
		return nil, err
	}
	return res.Results, nil
}

type getVariantsIn struct {
	ItemNumber string `json:"item_number" jsonschema:"Any one size of the product, from search_products, e.g. one length of a timber profile"`
	Location   string `json:"location,omitempty" jsonschema:"Postcode or suburb for this call only. Omit to use the saved location."`
}

type variant struct {
	ItemNumber string `json:"item_number"`
	Name       string `json:"name"`
	// LengthMM is the stock length when the name ends in one ("... 3.6m").
	LengthMM *float64 `json:"length_mm,omitempty"`
	// Price is at the user's saved store when it sells it, else at PriceAt,
	// the nearest store that does.
	Price         float64    `json:"price"`
	PriceAt       string     `json:"price_at"`
	UnitPrice     *unitPrice `json:"unit_price,omitempty"`
	AtUsersStore  *bool      `json:"at_users_store,omitempty"`
	StoresSelling int        `json:"stores_selling"`
	ThisItem      bool       `json:"this_item,omitempty"`
}

type getVariantsOut struct {
	ItemNumber     string    `json:"item_number"`
	Variants       []variant `json:"variants"`
	NotSoldNearby  int       `json:"not_sold_nearby"`
	PreferredStore *StoreRef `json:"preferred_store,omitempty"`
	Coverage       Coverage  `json:"coverage"`
	Note           string    `json:"note,omitempty"`
}

func registerGetVariants(s *mcp.Server, d *Deps) {
	addTool(s, &mcp.Tool{
		Name:        "get_variants",
		Title:       "Other sizes of a product",
		Annotations: lookup(),
		Description: "Every size Bunnings sells of the same product as one item number: each length of a timber profile, each " +
			"volume of a paint, each pack size. For each one sold in person nearby: its price at the user's saved store (or the " +
			"nearest that sells it), price per unit (per metre for timber), how many stores sell it, and length_mm when the name " +
			"ends in a length. Use it before choosing a length or pack size; to cut a list of pieces from a profile, plan_cuts " +
			"does the arithmetic. Stock is not checked: check_list does that.",
	}, func(ctx context.Context, req *mcp.CallToolRequest, in getVariantsIn) (*mcp.CallToolResult, getVariantsOut, error) {
		item, err := itemArg(in.ItemNumber)
		if err != nil {
			return nil, getVariantsOut{}, err
		}
		a, err := d.nearby(ctx, req, in.Location, 0)
		if err != nil {
			return nil, getVariantsOut{}, err
		}
		pref := d.preferredFor(in.Location)
		out := getVariantsOut{ItemNumber: item, Variants: []variant{}, PreferredStore: pref, Coverage: a.cov}
		if len(a.stores) == 0 {
			return textAndJSON(a.cov.Note, out), out, nil
		}
		stores := a.searchStores()
		out.Coverage.StoresCovered = len(stores)
		raws, err := d.variantsOf(ctx, item, stores, a.region)
		if err != nil {
			return nil, getVariantsOut{}, err
		}
		for _, r := range raws {
			offers := shop.Offers(r, stores)
			if len(offers) == 0 {
				out.NotSoldNearby++
				continue
			}
			h := hit(r, offers, pref)
			v := variant{ItemNumber: h.ItemNumber, Name: h.Name, UnitPrice: h.UnitPrice, StoresSelling: len(offers),
				Price: h.NearestStores[0].Price, PriceAt: h.NearestStores[0].Name, ThisItem: h.ItemNumber == item}
			if l, ok := shop.LengthFromName(h.Name); ok {
				v.LengthMM = &l
			}
			if pref != nil {
				at := h.PreferredStore != nil
				v.AtUsersStore = &at
				if at {
					v.Price, v.PriceAt = h.PreferredStore.Price, h.PreferredStore.Name
				}
			}
			out.Variants = append(out.Variants, v)
		}
		slices.SortStableFunc(out.Variants, func(a, b variant) int {
			switch {
			case a.LengthMM != nil && b.LengthMM != nil && *a.LengthMM != *b.LengthMM:
				return cmp.Compare(*a.LengthMM, *b.LengthMM)
			case (a.LengthMM == nil) != (b.LengthMM == nil):
				if a.LengthMM != nil {
					return -1
				}
				return 1
			}
			return strings.Compare(a.Name, b.Name)
		})
		summary := fmt.Sprintf("%s of item %s sold in person within %.0f km of %s.",
			plural(len(out.Variants), "size"), item, a.radius, a.place.Label())
		if out.NotSoldNearby > 0 {
			summary += fmt.Sprintf(" %d more not sold nearby.", out.NotSoldNearby)
		}
		if len(out.Variants) == 0 {
			out.Note = "No size of this product is sold in person nearby."
			summary += " " + out.Note
		}
		for _, v := range out.Variants {
			summary += fmt.Sprintf("\n- %s %s: $%.2f at %s", v.ItemNumber, v.Name, v.Price, v.PriceAt)
			if v.UnitPrice != nil && v.UnitPrice.Per != "" {
				summary += fmt.Sprintf(" ($%.2f per %s)", v.UnitPrice.Price, v.UnitPrice.Per)
			}
			if v.AtUsersStore != nil && !*v.AtUsersStore {
				summary += "; not at " + pref.Name
			}
		}
		return textAndJSON(summary, out), out, nil
	})
}
