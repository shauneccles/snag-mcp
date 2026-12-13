---
name: shopping-trip
description: Plan buying a project's materials in person at Bunnings with this server's tools. Work out the list, find what is sold nearby, pick the store, and read back the pick list in walking order. Use when the user wants to buy, price or locate hardware, timber, fittings, fixings or tools in a store, or asks what a job needs from the hardware shop.
---

# Shopping trip

The tools give live, location-filtered data. The judgement is yours: what the job
needs, which product, how many, and whether it fits in the car.

## 1. Where

The tools work from a saved location, and from a saved preferred store when there
is one. That store is the user's choice: price and plan for it, and suggest
another only when it cannot supply something, saying why. Never swap to the
nearest store on your own. If a tool says the location is not set, ask the user
for a postcode or suburb and call `set_location`. Never guess it. A `location`
argument is for a one-off trip somewhere else.

## 2. The list

Work out the job before searching: every material, fixing and consumable, with
sizes and quantities, and the assumptions behind them (board lengths, spacing,
waste). Say which items you assumed the user already has.

## 3. Search

- Run one narrow `search_products` per line, in the words the store uses:
  `90x45 treated pine`, `masonry drill bit 10mm`, not a whole sentence.
- When a search finds nothing, try other names before you tell the user it is not
  sold nearby. The store often names things by trade or by form rather than by use:
  a hanging digital scale is a `crane scale` or `luggage scale`, a 14 mm dowel is
  `timber dowel 14mm` or `dowel rod`, a hole saw for hinges is a `forstner bit`.
  Drop adjectives, try the singular, and search a size on its own.
- When the user names a brand or a push-fit system, pass `brand`. Push-fit systems
  do not mix.
- For timber, filter with `treatment`, `grade` and `species` rather than putting
  them in the words.
- A barcode the user scans off a product they have (12-14 digits) is a query on its
  own and finds that product.
- Quote prices as "from $x near you". They differ by store.

## 4. Choose

`get_product` gives specs, fitting details quoted from the listing, documents and
package size. `get_reviews` gives what buyers said: quote it as reviewers' opinions,
with how many reviews it rests on, and use `sort: "lowest"` to find the problems.
Do not suggest an item whose `availability.sold_nearby` is false. `get_variants`
lists every length or pack size of the same product, with prices. When pieces are
to be cut from timber, follow the cut-list skill: `plan_cuts` chooses the lengths.

## 5. The trip

Call `check_list` once with the whole list.

- No `store` and a preferred store saved: the pick list for that store.
  `store: "any"` ranks every nearby store instead, which is what to do when the
  preferred store cannot fill the list. The ranking gives every store's count of
  every line, so it also answers which store has the most of an item: never check
  stores one at a time for that.
- Read the pick list's stops in their order, with floor, aisle and bay, and give
  the total.
- Never drop a line silently. Tell the user to ask at the service desk, with the
  item number, for every line that is `stock_unknown`, `special_order`, or listed
  as not on the map (no aisle or bay). A `lookup_failed` line is different: the
  check itself failed (`problem` says why), so say it could not be checked and
  check it again later; it is not the store's answer. For `out_of_stock` or `short` lines, offer
  another store from a ranking or a substitute product.
- Give the load summary: the longest item and the known weight. A weight or size
  the listing does not publish is unknown: say so, and never estimate it. Items in
  `details_not_read` are not unpublished, only unread: say their weight could not
  be read just now.
- Stock is a count at the time of the check. The store's own website is the
  authority.
- When the trip has a time, check `get_store`: the regular hours, and whether it is
  open then. Public holidays may differ. It also lists services such as
  `courtesy-trailer` and `we-cut-timber`.

## When a call fails

A tool that says the site is limiting requests names the time to try again. Wait
until then and repeat only the call that failed; if the wait is long, tell the user
what is still unchecked. Never work around it by checking stores one at a time.
