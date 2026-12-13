package shop

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/kensantoso/snag-mcp/internal/bunnings"
)

func raw(t *testing.T, s string) bunnings.Raw {
	t.Helper()
	var r bunnings.Raw
	if err := json.Unmarshal([]byte(s), &r); err != nil {
		t.Fatal(err)
	}
	return r
}

// The search for stand-ins asks the one store for what it has in stock in
// the same base product or the item's most specific category, never the item
// itself, ranked by the name's words without the brand.
func TestAlternativesQuery(t *testing.T) {
	r := raw(t, `{"itemnumber":"9100010","name":"Examplo M8 Galvanised Nylon Lock Nut - 10 Pack","brandname":"Examplo",
		"baseproduct":"Base_9100010","categories":["|hardware|","|hardware|nuts|","|hardware|nuts|lock-nuts|"]}`)
	q, aq, ok := AlternativesQuery(r, Store{ID: "0101"})
	if !ok || q != "M8 OR Galvanised OR Nylon OR Lock OR Nut OR 10 OR Pack" {
		t.Errorf("q = %q", q)
	}
	for _, want := range []string{`@storeswithstock==(0101)`, `NOT @itemnumber==(9100010)`,
		`(@baseproduct==("Base_9100010") OR @categories=="|hardware|nuts|lock-nuts|")`, `@fulfilmentoptions_0101`} {
		if !strings.Contains(aq, want) {
			t.Errorf("aq %q lacks %q", aq, want)
		}
	}
	if _, _, ok := AlternativesQuery(raw(t, `{"itemnumber":"9100011","name":"Thing"}`), Store{ID: "0101"}); ok {
		t.Error("an item with no base product or category has a query")
	}
	if _, ok := BaseProductQuery(`Base") OR (@x`); ok {
		t.Error("BaseProductQuery took a malformed base")
	}
}
