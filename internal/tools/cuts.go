package tools

import (
	"context"
	"fmt"
	"slices"
	"strings"

	"github.com/kensantoso/snag-mcp/internal/shop"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

const maxCutPieces = 300

type cutIn struct {
	LengthMM float64 `json:"length_mm" jsonschema:"Finished length of the piece, in mm"`
	Quantity int     `json:"quantity,omitempty" jsonschema:"How many. Default 1."`
	Label    string  `json:"label,omitempty" jsonschema:"What the piece is, e.g. 'leg' or 'top rail'"`
}

type planCutsIn struct {
	ItemNumber  string   `json:"item_number" jsonschema:"Any length of the profile to cut from, from search_products; every length it is sold in is considered"`
	Cuts        []cutIn  `json:"cuts" jsonschema:"The pieces needed from this one profile"`
	KerfMM      *float64 `json:"kerf_mm,omitempty" jsonschema:"Width of the saw cut in mm, lost at every cut. Default 3."`
	MaxLengthMM float64  `json:"max_length_mm,omitempty" jsonschema:"The longest length the user can get home, in mm (ask them; a hatchback might take 2400). Omit for no limit."`
	Store       string   `json:"store,omitempty" jsonschema:"Store id or name whose prices to plan with. Omit for the user's saved store, else the nearest."`
	Location    string   `json:"location,omitempty" jsonschema:"Postcode or suburb for this call only. Omit to use the saved location."`
}

type buyLine struct {
	ItemNumber string  `json:"item_number"`
	Name       string  `json:"name"`
	LengthMM   float64 `json:"length_mm"`
	Quantity   int     `json:"quantity"`
	UnitPrice  float64 `json:"unit_price"`
	Total      float64 `json:"total"`
}

type unusedLength struct {
	ItemNumber string `json:"item_number"`
	Name       string `json:"name"`
	// Reason: not_sold_at_store, length_unknown or longer_than_max_length.
	Reason string `json:"reason"`
}

type planCutsOut struct {
	Store    StoreRef       `json:"store"`
	Buy      []buyLine      `json:"buy"`
	Plan     shop.CutPlan   `json:"plan"`
	KerfMM   float64        `json:"kerf_mm"`
	Unused   []unusedLength `json:"lengths_not_used,omitempty"`
	Coverage Coverage       `json:"coverage"`
	Note     string         `json:"note"`
}

func registerPlanCuts(s *mcp.Server, d *Deps) {
	addTool(s, &mcp.Tool{
		Name:        "plan_cuts",
		Title:       "Plan cuts from stock lengths",
		Annotations: lookup(),
		Description: "Work out which lengths of one timber profile (or dowel, moulding, rod) to buy to cut a list of pieces, " +
			"and how to cut each board, at one store's prices: the user's saved store unless another is named. Every length " +
			"the profile is sold in there is considered; max_length_mm leaves out lengths the user cannot get home. The answer " +
			"is the buy list (item numbers and quantities, ready for check_list), each board's cuts and offcut, the cost and " +
			"the waste. It is a good plan, not a proven optimum. It checks prices, not stock: run check_list on the buy list. " +
			"Lengths are nominal, so add a few mm to a piece whose ends must be squared. Call it once per profile.",
	}, func(ctx context.Context, req *mcp.CallToolRequest, in planCutsIn) (*mcp.CallToolResult, planCutsOut, error) {
		item, err := itemArg(in.ItemNumber)
		if err != nil {
			return nil, planCutsOut{}, err
		}
		kerf := 3.0
		if in.KerfMM != nil {
			kerf = *in.KerfMM
		}
		if kerf < 0 || kerf > 20 {
			return nil, planCutsOut{}, fmt.Errorf("kerf_mm must be between 0 and 20")
		}
		var pieces []shop.Piece
		for _, c := range in.Cuts {
			q := max(c.Quantity, 1)
			if c.LengthMM <= 0 || c.LengthMM > 20000 {
				return nil, planCutsOut{}, fmt.Errorf("each cut's length_mm must be between 1 and 20000")
			}
			if len(pieces)+q > maxCutPieces {
				return nil, planCutsOut{}, fmt.Errorf("at most %d pieces in one plan", maxCutPieces)
			}
			for range q {
				pieces = append(pieces, shop.Piece{LengthMM: c.LengthMM, Label: c.Label})
			}
		}
		if len(pieces) == 0 {
			return nil, planCutsOut{}, fmt.Errorf("cuts is required: the pieces needed, with length_mm and quantity")
		}
		a, err := d.nearby(ctx, req, in.Location, 0)
		if err != nil {
			return nil, planCutsOut{}, err
		}
		st, err := d.storeFor(ctx, a, in.Store, in.Location)
		if err != nil {
			return nil, planCutsOut{}, err
		}
		stores := a.searchStores()
		if !slices.ContainsFunc(stores, func(s shop.Store) bool { return s.ID == st.ID }) {
			stores = append([]shop.Store{st}, stores...)
		}
		raws, err := d.variantsOf(ctx, item, stores, a.region)
		if err != nil {
			return nil, planCutsOut{}, err
		}
		out := planCutsOut{Store: StoreRef{ID: st.ID, Name: st.Name}, KerfMM: kerf, Coverage: a.cov, Buy: []buyLine{}}
		out.Coverage.StoresCovered = 1
		var stock []shop.StockLength
		for _, r := range raws {
			name := strings.TrimSpace(r.Str("name"))
			u := unusedLength{ItemNumber: r.Str("itemnumber"), Name: name}
			offers := shop.Offers(r, []shop.Store{st})
			l, known := shop.LengthFromName(name)
			switch {
			case len(offers) == 0:
				u.Reason = "not_sold_at_store"
			case !known:
				u.Reason = "length_unknown"
			case in.MaxLengthMM > 0 && l > in.MaxLengthMM:
				u.Reason = "longer_than_max_length"
			default:
				stock = append(stock, shop.StockLength{ItemNumber: u.ItemNumber, Name: name, LengthMM: l, Price: offers[0].Price})
				continue
			}
			out.Unused = append(out.Unused, u)
		}
		if len(stock) == 0 {
			return nil, planCutsOut{}, fmt.Errorf("no length of item %s with a known length is sold at %s within the limits; "+
				"get_variants lists its sizes", item, st.Name)
		}
		plan, err := shop.PlanCuts(pieces, stock, kerf)
		if err != nil {
			return nil, planCutsOut{}, err
		}
		out.Plan = plan
		at := map[string]int{}
		for _, b := range plan.Boards {
			i, ok := at[b.ItemNumber]
			if !ok {
				i = len(out.Buy)
				at[b.ItemNumber] = i
				out.Buy = append(out.Buy, buyLine{ItemNumber: b.ItemNumber, Name: b.Name, LengthMM: b.LengthMM, UnitPrice: b.Price})
			}
			out.Buy[i].Quantity++
			out.Buy[i].Total = round2(out.Buy[i].UnitPrice * float64(out.Buy[i].Quantity))
		}
		out.Note = "Prices at " + st.Name + " now; stock is not checked, so run check_list on buy. Lengths are nominal."
		var b strings.Builder
		fmt.Fprintf(&b, "Cut plan for %s at %s (kerf %g mm): $%.2f, %.1f%% offcut.", plural(len(pieces), "piece"), st.Name, kerf, plan.Cost, plan.WastePct)
		for _, l := range out.Buy {
			fmt.Fprintf(&b, "\n- buy %d x %s %s at $%.2f", l.Quantity, l.ItemNumber, l.Name, l.UnitPrice)
		}
		for i, bd := range plan.Boards {
			var cuts []string
			for _, p := range bd.Pieces {
				c := fmt.Sprintf("%g", p.LengthMM)
				if p.Label != "" {
					c += " " + p.Label
				}
				cuts = append(cuts, c)
			}
			fmt.Fprintf(&b, "\nBoard %d, %g mm: %s; offcut %g mm", i+1, bd.LengthMM, strings.Join(cuts, ", "), bd.OffcutMM)
		}
		for _, u := range out.Unused {
			fmt.Fprintf(&b, "\nNot used: %s %s (%s)", u.ItemNumber, u.Name, u.Reason)
		}
		b.WriteString("\n" + out.Note)
		return textAndJSON(b.String(), out), out, nil
	})
}
