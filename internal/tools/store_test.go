package tools

import (
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/kensantoso/snag-mcp/internal/bunnings"
)

// An invented week: weekdays 06:00-21:00, Saturday 07:30-19:00, Sunday shut.
var week = []bunnings.DayHours{
	{Day: "MONDAY", Opens: "06:00", Closes: "21:00"}, {Day: "TUESDAY", Opens: "06:00", Closes: "21:00"},
	{Day: "WEDNESDAY", Opens: "06:00", Closes: "21:00"}, {Day: "THURSDAY", Opens: "06:00", Closes: "21:00"},
	{Day: "FRIDAY", Opens: "06:00", Closes: "21:00"}, {Day: "SATURDAY", Opens: "07:30", Closes: "19:00"},
	{Day: "SUNDAY", Closed: true},
}

func melbourne(t *testing.T, day, hour, minute int) time.Time {
	t.Helper()
	loc, err := time.LoadLocation("Australia/Melbourne")
	if err != nil {
		t.Fatal(err)
	}
	return time.Date(2026, 12, day, hour, minute, 0, 0, loc)
}

// Open and closed are read in the store's own zone, and a closed Sunday
// sends the next opening to Monday.
func TestOpenNow(t *testing.T) {
	for _, c := range []struct {
		day, hour, minute int
		open              bool
		next              string
	}{
		{12, 10, 0, true, "closes 19:00"},          // Saturday morning
		{12, 7, 0, false, "opens 07:30 today"},     // Saturday, early
		{12, 19, 0, false, "opens 06:00 Monday"},   // Saturday at closing: Sunday is shut
		{13, 12, 0, false, "opens 06:00 tomorrow"}, // Sunday
		{14, 20, 59, true, "closes 21:00"},         // Monday, last minute
	} {
		at := melbourne(t, c.day, c.hour, c.minute)
		// The same instant from a server in another zone.
		open, next, ok := openNow(week, "Australia/Melbourne", at.UTC())
		if !ok || open != c.open || next != c.next {
			t.Errorf("%s: open %v, %q, %v; want %v, %q", at.Format("Mon 15:04"), open, next, ok, c.open, c.next)
		}
	}
	if _, _, ok := openNow(nil, "Australia/Melbourne", time.Now()); ok {
		t.Error("no published hours read as known")
	}
	if _, _, ok := openNow(week, "", time.Now()); ok {
		t.Error("no time zone read as known")
	}
	// A day whose times could not be read is unknown, not closed.
	unread := append([]bunnings.DayHours{}, week...)
	unread[5] = bunnings.DayHours{Day: "SATURDAY"}
	if _, _, ok := openNow(unread, "Australia/Melbourne", melbourne(t, 12, 10, 0)); ok {
		t.Error("a day with unread times read as known")
	}
}

// get_store gives the saved store's hours, phone and services from the
// store list already fetched, and whether it is open at the moment.
func TestGetStore(t *testing.T) {
	f := newFakeBunnings(t)
	cs := sessionWith(t, &Deps{API: f.api(), ConfigPath: filepath.Join(t.TempDir(), "config.json"),
		Now: func() time.Time { return melbourne(t, 12, 18, 0) }})
	out, text := call[getStoreOut](t, cs, "get_store", map[string]any{"location": "3194"})
	if out.StoreID != "0101" || out.Phone != "03 9000 0000" || out.OpenNow == nil || !*out.OpenNow || out.Next != "closes 19:00" {
		t.Errorf("store = %+v", out)
	}
	if len(out.Hours) != 7 || out.Hours[6] != (bunnings.DayHours{Day: "SUNDAY", Closed: true}) || out.Hours[5].Opens != "07:30" {
		t.Errorf("hours = %+v", out.Hours)
	}
	if strings.Join(out.Services, ",") != "we-cut-timber,courtesy-trailer" || !out.ClickAndCollect {
		t.Errorf("services = %v, click and collect %v", out.Services, out.ClickAndCollect)
	}
	if !strings.Contains(text, "Open now; closes 19:00.") || !strings.Contains(text, "Services: we-cut-timber, courtesy-trailer.") {
		t.Errorf("summary = %q", text)
	}
}
