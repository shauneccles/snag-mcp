package shop

import "testing"

func TestLengthFromName(t *testing.T) {
	for name, want := range map[string]float64{
		"Example 90 x 45mm H3 Treated Pine Framing 3.0m": 3000,
		"Example 42 x 19mm Pine Moulding 5.4m":           5400,
		"Example Dowel 12mm x 1.2m":                      1200,
	} {
		if got, ok := LengthFromName(name); !ok || got != want {
			t.Errorf("%q: %v %v, want %v", name, got, ok, want)
		}
	}
	for _, name := range []string{"Example Plywood 2400 x 1200mm", "Example PVA Glue 250ml", "Example Hinge 75mm", ""} {
		if got, ok := LengthFromName(name); ok {
			t.Errorf("%q read as %v mm", name, got)
		}
	}
}
