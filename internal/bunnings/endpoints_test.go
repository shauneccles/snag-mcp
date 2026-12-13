package bunnings

import "testing"

// A product page's address and a shelf label's item number are the item; a
// size, another site's link or a stray word is not.
func TestItemNumberIn(t *testing.T) {
	for in, want := range map[string]string{
		"0563516":   "0563516",
		" 0563516 ": "0563516",
		"https://www.bunnings.com.au/example-m8-x-1-2m-galvanised-threaded-rod_p9100004": "9100004",
		"bunnings.com.au/example-rod_p9100004?store=6400#reviews":                        "9100004",
		"I/N: 9100004":                         "9100004",
		"Item No. 9100004":                     "9100004",
		"#9100004":                             "9100004",
		"https://www.example.com/rod_p9100004": "",
		"https://www.bunnings.com.au/products/building-hardware": "",
		"M8 rod 9100004": "",
		"123":            "",
	} {
		got, ok := ItemNumberIn(in)
		if got != want || ok != (want != "") {
			t.Errorf("ItemNumberIn(%q) = %q, %v; want %q", in, got, ok, want)
		}
	}
}
