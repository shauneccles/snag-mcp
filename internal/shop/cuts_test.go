package shop

import (
	"strings"
	"testing"
)

// Invented prices per length, cheaper per metre the longer the board, as
// timber usually is.
var pine = []StockLength{
	{"9000024", "2.4m", 2400, 12.00},
	{"9000036", "3.6m", 3600, 16.50},
	{"9000048", "4.8m", 4800, 21.00},
	{"9000054", "5.4m", 5400, 23.00},
}

func pieces(lengthMM float64, n int) []Piece {
	out := make([]Piece, n)
	for i := range out {
		out[i] = Piece{LengthMM: lengthMM}
	}
	return out
}

func TestPlanCuts(t *testing.T) {
	// Six 1.2 m legs with a 3 mm kerf. Two legs need 2,403 mm, so a 2.4 m
	// board holds one; a 3.6 m board two (three need 3,606); a 4.8 m board
	// three (four need 4,809); a 5.4 m board four. The cheapest is one 5.4 m
	// board for four ($23) and one 3.6 m board for two ($16.50): $39.50,
	// against $42 for two 4.8 m boards and $46 for two 5.4 m boards.
	plan, err := PlanCuts(pieces(1200, 6), pine, 3)
	if err != nil {
		t.Fatal(err)
	}
	if plan.Cost != 39.5 || len(plan.Boards) != 2 || plan.Boards[0].ItemNumber != "9000054" || len(plan.Boards[0].Pieces) != 4 ||
		plan.Boards[1].ItemNumber != "9000036" || plan.Boards[1].OffcutMM != 1197 || plan.WastePct != 20 {
		t.Fatalf("legs: %+v", plan)
	}
	for _, b := range plan.Boards {
		if used(b.Pieces, 3) > b.LengthMM {
			t.Errorf("board %v overfull: %+v", b.LengthMM, b.Pieces)
		}
	}

	// Mixed lengths: every cut is placed once, no board is overfull, and the
	// totals add up.
	mixed := append(append(pieces(1800, 4), pieces(900, 5)...), pieces(450, 6)...)
	plan, err = PlanCuts(mixed, pine, 3)
	if err != nil {
		t.Fatal(err)
	}
	var n int
	var cost, cut, stock float64
	for _, b := range plan.Boards {
		n += len(b.Pieces)
		cost += b.Price
		stock += b.LengthMM
		for _, p := range b.Pieces {
			cut += p.LengthMM
		}
		if used(b.Pieces, 3) > b.LengthMM || b.OffcutMM < 0 {
			t.Errorf("board %v overfull: %+v", b.LengthMM, b.Pieces)
		}
	}
	if n != len(mixed) || cut != 4*1800+5*900+6*450 || plan.CutMM != cut || plan.StockMM != stock || plan.Cost != cost {
		t.Errorf("mixed: %d pieces, cut %v, plan %+v", n, cut, plan)
	}
	// No plan here costs more than cutting everything from 5.4 m boards one
	// after another, which needs ceil(14,400 + kerf / 5,400) = 3 boards ($69).
	if plan.Cost > 69 {
		t.Errorf("mixed costs $%v", plan.Cost)
	}

	if _, err := PlanCuts(pieces(6000, 1), pine, 3); err == nil || !strings.Contains(err.Error(), "6000 mm") {
		t.Errorf("a 6 m cut from at most 5.4 m: %v", err)
	}
}
