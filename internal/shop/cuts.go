package shop

import (
	"fmt"
	"math"
	"slices"
	"strings"
)

// Piece is one cut the user needs.
type Piece struct {
	LengthMM float64 `json:"length_mm"`
	Label    string  `json:"label,omitempty"`
}

// StockLength is one length the profile is sold in, priced at one store.
type StockLength struct {
	ItemNumber string  `json:"item_number"`
	Name       string  `json:"name"`
	LengthMM   float64 `json:"length_mm"`
	Price      float64 `json:"price"`
}

// Board is one length bought and what is cut from it, longest first.
type Board struct {
	StockLength
	Pieces   []Piece `json:"cuts"`
	OffcutMM float64 `json:"offcut_mm"`
}

// CutPlan is what to buy and how to cut it.
type CutPlan struct {
	Boards   []Board `json:"boards"`
	Cost     float64 `json:"cost"`
	CutMM    float64 `json:"cut_total_mm"`
	StockMM  float64 `json:"stock_total_mm"`
	WastePct float64 `json:"waste_percent"`
}

// PlanCuts chooses stock lengths and cuts every piece from them, losing kerf
// to each cut. It is a heuristic, not an optimum: every pieces-into-boards
// packing it tries (first fit and best fit, longest piece first, into each
// stock length) has each board then bought in the cheapest length that holds
// its cuts, and the cheapest plan wins, then the one with less offcut, then
// fewer boards. A piece longer than every stock length is an error naming it.
func PlanCuts(pieces []Piece, stock []StockLength, kerf float64) (CutPlan, error) {
	if len(pieces) == 0 {
		return CutPlan{}, fmt.Errorf("no cuts given")
	}
	if len(stock) == 0 {
		return CutPlan{}, fmt.Errorf("no stock length to cut from")
	}
	stock = slices.Clone(stock)
	slices.SortStableFunc(stock, func(a, b StockLength) int {
		if a.LengthMM != b.LengthMM {
			return cmpF(a.LengthMM, b.LengthMM)
		}
		return cmpF(a.Price, b.Price)
	})
	longest := stock[len(stock)-1].LengthMM
	var tooLong []string
	for _, p := range pieces {
		if p.LengthMM > longest {
			tooLong = append(tooLong, fmt.Sprintf("%.0f mm", p.LengthMM))
		}
	}
	if len(tooLong) > 0 {
		return CutPlan{}, fmt.Errorf("cuts longer than the longest stock length (%.0f mm): %s", longest, strings.Join(tooLong, ", "))
	}
	sorted := slices.Clone(pieces)
	slices.SortStableFunc(sorted, func(a, b Piece) int { return cmpF(b.LengthMM, a.LengthMM) })

	var best *CutPlan
	for _, s := range stock {
		if s.LengthMM < sorted[0].LengthMM {
			continue
		}
		for _, bestFit := range []bool{false, true} {
			plan := buy(pack(sorted, s.LengthMM, kerf, bestFit), stock, kerf)
			if best == nil || better(plan, *best) {
				best = &plan
			}
		}
	}
	return *best, nil
}

func cmpF(a, b float64) int {
	switch {
	case a < b:
		return -1
	case a > b:
		return 1
	}
	return 0
}

func used(cuts []Piece, kerf float64) float64 {
	var u float64
	for _, p := range cuts {
		u += p.LengthMM
	}
	if len(cuts) > 1 {
		u += kerf * float64(len(cuts)-1)
	}
	return u
}

// pack puts the pieces, longest first, into boards of one length: into the
// first that has room, or with bestFit the one left with least room.
func pack(pieces []Piece, length, kerf float64, bestFit bool) [][]Piece {
	var bins [][]Piece
	for _, p := range pieces {
		at, room := -1, math.Inf(1)
		for i, b := range bins {
			left := length - used(b, kerf) - kerf - p.LengthMM
			if left < 0 || (at >= 0 && (!bestFit || left >= room)) {
				continue
			}
			at, room = i, left
		}
		if at < 0 {
			bins = append(bins, []Piece{p})
		} else {
			bins[at] = append(bins[at], p)
		}
	}
	return bins
}

// buy chooses, for each board's cuts, the cheapest stock length that holds
// them, the shorter on a tie.
func buy(bins [][]Piece, stock []StockLength, kerf float64) CutPlan {
	var plan CutPlan
	for _, b := range bins {
		u := used(b, kerf)
		var pick *StockLength
		for i := range stock {
			s := &stock[i]
			if s.LengthMM >= u && (pick == nil || s.Price < pick.Price) {
				pick = s
			}
		}
		board := Board{StockLength: *pick, Pieces: b, OffcutMM: math.Round(pick.LengthMM - u)}
		plan.Boards = append(plan.Boards, board)
		plan.Cost += pick.Price
		plan.StockMM += pick.LengthMM
		for _, p := range b {
			plan.CutMM += p.LengthMM
		}
	}
	slices.SortStableFunc(plan.Boards, func(a, b Board) int { return cmpF(b.LengthMM, a.LengthMM) })
	plan.Cost = math.Round(plan.Cost*100) / 100
	plan.WastePct = math.Round((plan.StockMM-plan.CutMM)/plan.StockMM*1000) / 10
	return plan
}

func better(a, b CutPlan) bool {
	switch {
	case math.Abs(a.Cost-b.Cost) > 0.005:
		return a.Cost < b.Cost
	case a.StockMM != b.StockMM:
		return a.StockMM < b.StockMM
	}
	return len(a.Boards) < len(b.Boards)
}
