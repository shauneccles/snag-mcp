package shop

import "testing"

// A name with equivalents is searched for by all of them, whatever its case
// or number; other words, and queries that are already expressions, are left
// alone.
func TestWithEquivalents(t *testing.T) {
	for in, want := range map[string]string{
		"M8 nyloc nut":        "M8 ((nyloc) OR (nylon lock)) nut",
		"Zip Ties 300mm":      "((zip tie) OR (cable tie)) 300mm",
		"lag screw M10":       "((lag bolt) OR (lag screw) OR (coach screw)) M10",
		"cordless drill":      "cordless drill",
		"2x4 stud 2.4m":       "((2x4 stud) OR (90x45 framing)) 2.4m",
		"2x4 2.4m":            "((2x4) OR (90x45)) 2.4m",
		"(M8 nyloc) OR (nut)": "(M8 nyloc) OR (nut)",
	} {
		if got := WithEquivalents(in); got != want {
			t.Errorf("WithEquivalents(%q) = %q, want %q", in, got, want)
		}
	}
}
