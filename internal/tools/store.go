package tools

import (
	"context"
	"fmt"
	"strings"
	"time"
	_ "time/tzdata" // store time zones, wherever the server runs

	"github.com/kensantoso/snag-mcp/internal/bunnings"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

type getStoreIn struct {
	Store    string `json:"store,omitempty" jsonschema:"Store id or name. Omit for the user's saved store, or the nearest when none is saved."`
	Location string `json:"location,omitempty" jsonschema:"Postcode or suburb for this call only. Omit to use the saved location."`
}

type getStoreOut struct {
	StoreID    string  `json:"store_id"`
	Name       string  `json:"name"`
	Address    string  `json:"address,omitempty"`
	Phone      string  `json:"phone,omitempty"`
	DistanceKM float64 `json:"distance_km"`
	// PreferredStore says this is the user's saved store.
	PreferredStore bool `json:"preferred_store"`
	// OpenNow is null when the store publishes no hours.
	OpenNow *bool `json:"open_now"`
	// Next is when that changes, in store-local time: "closes 21:00" or
	// "opens 07:00 Sunday".
	Next            string              `json:"next_change,omitempty"`
	TimeZone        string              `json:"time_zone,omitempty"`
	Hours           []bunnings.DayHours `json:"hours"`
	Services        []string            `json:"services"`
	ClickAndCollect bool                `json:"click_and_collect"`
	DriveAndCollect bool                `json:"drive_and_collect"`
	Note            string              `json:"note,omitempty"`
}

func registerGetStore(s *mcp.Server, d *Deps) {
	addTool(s, &mcp.Tool{
		Name:        "get_store",
		Title:       "Store hours and services",
		Annotations: lookup(),
		Description: "One store's address, phone, regular opening hours (store-local) and whether it is open now, and the " +
			"services it lists, by machine name: we-cut-timber (cuts timber to size), courtesy-trailer (a trailer to borrow), " +
			"trailer-hire, key-cutting, colour-matching, free-tinting, gas-swap, diy-workshops, click-collect, we-will-deliver, " +
			"trade, and others. Use it before sending the user to a store at a set time, or when they ask whether a store can " +
			"cut timber, lend a trailer and so on; a service not listed is one the store does not list, so say that rather than no. " +
			"Hours are the regular week: public holidays may differ.",
	}, func(ctx context.Context, req *mcp.CallToolRequest, in getStoreIn) (*mcp.CallToolResult, getStoreOut, error) {
		a, err := d.nearby(ctx, req, in.Location, 0)
		if err != nil {
			return nil, getStoreOut{}, err
		}
		st, err := d.storeFor(ctx, a, in.Store, in.Location)
		if err != nil {
			return nil, getStoreOut{}, err
		}
		raw, err := d.rawStore(ctx, a, st.ID)
		if err != nil {
			return nil, getStoreOut{}, err
		}
		out := getStoreOut{
			StoreID: st.ID, Name: st.Name, Address: raw.Address, Phone: raw.Phone, DistanceKM: st.DistanceKM,
			PreferredStore: isPreferred(d.preferredFor(in.Location), st.ID), TimeZone: raw.TimeZone, Hours: raw.Hours,
			Services: raw.Services, ClickAndCollect: raw.ClickAndCollect, DriveAndCollect: raw.DriveAndCollect,
		}
		if out.Hours == nil {
			out.Hours = []bunnings.DayHours{}
		}
		if out.Services == nil {
			out.Services = []string{}
		}
		summary := fmt.Sprintf("%s (%s), %.1f km from %s", st.Name, st.ID, st.DistanceKM, a.place.Label())
		if out.PreferredStore {
			summary += ", the user's store"
		}
		summary += "."
		if open, next, ok := openNow(raw.Hours, raw.TimeZone, d.now()); ok {
			out.OpenNow, out.Next = &open, next
			if open {
				summary += " Open now; " + next + "."
			} else {
				summary += " Closed now; " + next + "."
			}
		} else {
			out.Note = "This store publishes no opening hours."
			summary += " " + out.Note
		}
		if out.Phone != "" {
			summary += " Phone " + out.Phone + "."
		}
		if len(out.Services) > 0 {
			summary += " Services: " + strings.Join(out.Services, ", ") + "."
		} else {
			summary += " It lists no services."
		}
		return textAndJSON(summary, out), out, nil
	})
}

func isPreferred(pref *StoreRef, id string) bool { return pref != nil && pref.ID == id }

// rawStore is the store record, with its hours and services, from the store
// list the area came from, or the wide one findStore falls back on.
func (d *Deps) rawStore(ctx context.Context, a *area, id string) (bunnings.Store, error) {
	for _, r := range []float64{a.radius, maxRadiusKM} {
		list, err := d.storesNear(ctx, a.place.Lat, a.place.Lon, r+10, 150)
		if err != nil {
			return bunnings.Store{}, err
		}
		for _, s := range list {
			if s.ID == id {
				return s, nil
			}
		}
	}
	return bunnings.Store{}, fmt.Errorf("store %s is not in the store list", id)
}

func (d *Deps) now() time.Time {
	if d.Now != nil {
		return d.Now()
	}
	return time.Now()
}

// openNow says whether a store is open at t, by its regular hours in its
// time zone, and when that next changes. ok is false when it publishes no
// hours or an unknown zone, which is unknown, not closed.
func openNow(hours []bunnings.DayHours, zone string, t time.Time) (open bool, next string, ok bool) {
	loc, err := time.LoadLocation(zone)
	if len(hours) == 0 || zone == "" || err != nil {
		return false, "", false
	}
	t = t.In(loc)
	byDay := map[string]bunnings.DayHours{}
	for _, h := range hours {
		byDay[strings.ToUpper(h.Day)] = h
	}
	clock := t.Format("15:04")
	today, known := byDay[strings.ToUpper(t.Weekday().String())]
	if !known || (!today.Closed && (today.Opens == "" || today.Closes == "")) {
		return false, "", false
	}
	if !today.Closed && today.Opens <= clock && clock < today.Closes {
		return true, "closes " + today.Closes, true
	}
	if !today.Closed && clock < today.Opens {
		return false, "opens " + today.Opens + " today", true
	}
	for i := 1; i <= 7; i++ {
		day := t.AddDate(0, 0, i).Weekday()
		h, known := byDay[strings.ToUpper(day.String())]
		if known && !h.Closed && h.Opens != "" {
			when := day.String()
			if i == 1 {
				when = "tomorrow"
			}
			return false, "opens " + h.Opens + " " + when, true
		}
	}
	return false, "no opening day published", true
}
