package shop

import (
	"reflect"
	"slices"
	"testing"

	"github.com/kensantoso/snag-mcp/internal/bunnings"
)

// The facet gives paths at more than one depth; only the most specific are
// categories to offer, and anything that is not a path is not one.
func TestCategories(t *testing.T) {
	vals := []bunnings.FacetValue{
		{Value: "|hardware|", Count: 20},
		{Value: "|hardware|hooks|picture-hanging-hooks|", Count: 13},
		{Value: "|hardware|hooks|", Count: 13},
		{Value: "|hardware|rigging|", Count: 3},
		{Value: "Scales", Count: 2},
		{Value: "|tools|measuring|scales|", Count: 2},
	}
	got := Categories(vals, 2)
	want := []Category{
		{ID: "|hardware|hooks|picture-hanging-hooks|", Name: "picture hanging hooks", In: "hooks", Count: 13},
		{ID: "|hardware|rigging|", Name: "rigging", In: "hardware", Count: 3},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("Categories = %+v", got)
	}
	if !ValidCategory("|tools|measuring|scales|") || ValidCategory("|tools|a b|") || ValidCategory("tools") || ValidCategory(`|a") OR (@x|`) {
		t.Error("ValidCategory")
	}
}

func TestLooseQuery(t *testing.T) {
	for q, want := range map[string]string{
		"travel luggage scale": "(luggage scale) OR (travel scale) OR (travel luggage)",
		"food dehydrator":      "food OR dehydrator",
		"dehydrator":           "",
	} {
		if got := LooseQuery(q); got != want {
			t.Errorf("LooseQuery(%q) = %q", q, got)
		}
	}
}

func TestWithCategories(t *testing.T) {
	got := WithCategories("Example Privacy Knob Set", []string{"|building-hardware|door-hardware|door-knobs-sets|", "not a path"})
	if want := "Example Privacy Knob Set | door hardware | door knobs sets"; got != want {
		t.Errorf("WithCategories = %q, want %q", got, want)
	}
	if got := WithCategories("Example Rod", nil); got != "Example Rod" {
		t.Errorf("WithCategories with no paths = %q", got)
	}
	// Observed 2026-12-13: "door knob" found knob sets that lack "door" in
	// their names; the category names it. The department does not count.
	knob := WithCategories("Ikonic Bright Chrome Ruby Privacy Knob Set", []string{"|building-hardware|door-hardware|door-knobs-sets|"})
	if l := LacksWords(knob, "door knob"); l != nil {
		t.Errorf("LacksWords(knob set in door-knobs-sets, door knob) = %v", l)
	}
	plug := WithCategories("Example Single Outlet Plug", []string{"|electrical-smart-home|power-points|"})
	if l := LacksWords(plug, "smart plug"); !slices.Equal(l, []string{"smart"}) {
		t.Errorf("LacksWords(plug in electrical-smart-home, smart plug) = %v, want [smart]", l)
	}
}

func TestNamedWith(t *testing.T) {
	if !NamedWith("Digital Luggage Scale 50kg", "luggage scale") || NamedWith("Gorilla 7kg Compact Digital Scale", "luggage scale") ||
		NamedWith("anything", " ") {
		t.Error("NamedWith")
	}
}

func TestStripSizes(t *testing.T) {
	for q, want := range map[string][2]any{
		"dowel 14mm":               {"dowel", []string{"14mm"}},
		"PLA filament 1.75mm":      {"PLA filament", []string{"1.75mm"}},
		"M8 zinc threaded rod 1m":  {"zinc threaded rod", []string{"M8", "1m"}},
		"90x45 treated pine 2.4m":  {"treated pine", []string{"90x45", "2.4m"}},
		"hanging scale 50kg":       {"hanging scale", []string{"50kg"}},
		"decking screws 500":       {"decking screws", []string{"500"}},
		"digital hanging scale":    {"digital hanging scale", []string(nil)},
		"14mm":                     {"14mm", []string(nil)},
		"18V brushless drill skin": {"brushless drill skin", []string{"18V"}},
	} {
		rest, dropped := StripSizes(q)
		if rest != want[0] || !reflect.DeepEqual(dropped, want[1]) {
			t.Errorf("StripSizes(%q) = %q, %q", q, rest, dropped)
		}
	}
}

func TestLacksWords(t *testing.T) {
	for _, c := range []struct {
		name, query string
		want        []string
	}{
		{"Example M8 x 1.2m Galvanised Threaded Rod", "M8 zinc threaded rod 1m", []string{"zinc", "1m"}},
		{"Example Treated Pine Post 90 x 90mm", "pine posts", nil},
		{"Example Plastic Storage Box", "storage boxes", nil},
		{"Example Hex Nut", "nyloc nut Nyloc", []string{"nyloc"}},
		{"Example M8 Zinc Plated Nylon Lock Nut", "M8 nyloc nut", nil},
		{"Example 150mm Cable Ties - 25 Pack", "zip ties", nil},
		{"Example Zip Lock Bag", "zip ties", []string{"zip", "ties"}},
		{"Example Folding Saw Horse", "sawhorse", nil},
		{"Example 3.6kg Sledge Hammer", "sledgehammer", nil},
		{"Example 2000W Ceramic Tower Heater", "space heater", nil},
		{"Example Indoor Wood Heater", "space heater", []string{"space", "heater"}},
		{"Example 40mm P Trap", "p-trap", nil},
		{"Example 3 Step Aluminium Ladder", "aluminum ladder", nil},
		{"Example 9kg Propane Gas Cylinder", "propane tank", nil},
		{"Example 9kg Propane Gas Cylinder", "propane torch", []string{"torch"}},
		{"Example 20L Wet & Dry Vacuum", "wet and dry vacuum", nil},
		{"Example 20L Wet & Dry Vacuum", "shop vac", nil},
		{"Example Bus Bar", "bus", nil},
		{"Example 90 x 45mm H3 Treated Pine - 2.4m", "90x45 treated pine 2.4m", nil},
		{"Example 90 x 45 x 2400mm Pine", "45x2400 pine", nil},
		{"Example 70 x 35mm Pine", "90x45mm pine", []string{"90x45mm"}},
	} {
		if got := LacksWords(c.name, c.query); !slices.Equal(got, c.want) {
			t.Errorf("LacksWords(%q, %q) = %v, want %v", c.name, c.query, got, c.want)
		}
	}
	if NamedWith("Example Rod", " ") {
		t.Error("an empty query names everything")
	}
}
