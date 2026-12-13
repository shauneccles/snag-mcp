---
name: cut-list
description: Turn a project's cut list into timber to buy at Bunnings. Choose each profile, let plan_cuts pick the stock lengths and cuts within what fits in the car, then check stock and plan the trip. Use when the user has pieces to cut (a parts list, a drawing, "four legs at 720 mm") from timber, dowel, moulding or rod.
---

# Cut list

`plan_cuts` does the arithmetic: kerf, which lengths, which board each piece comes
from. Your part is the profiles, the limits and reading the plan back. Never pack
pieces into boards yourself.

## 1. The pieces

Group the pieces by profile: section and material, e.g. legs in 90x45, rails in
70x35. For each piece, take the finished length in mm, how many, and a label
("leg", "top rail"). Take them from the user's list or parts file. Ask about
anything missing; never invent a dimension.

## 2. The profile

Run one `search_products` per profile, filtered on the timber fields:

- `treatment`: `H3` outside above the ground, `H4` in the ground or for posts
  in concrete, `untreated` indoors.
- `grade`: `MGP10` for framing that carries load.
- `species`: when the user names one.

Say which you chose and why. Each hit's `timber` gives the values as published.
If an H-level search finds little, try the preservative (`CCA`, `Micropro`); the
description explains why. Any one length's item number stands for the profile.

## 3. Getting it home

Ask for the longest length the user can carry home and pass it as `max_length_mm`.
`get_store` shows whether the store lists `courtesy-trailer` or `trailer-hire`,
which would lift that limit, and `we-cut-timber`. A store that cuts timber may
charge, or cut only some things, so tell the user to ask at the store; never
promise it.

## 4. Plan

Call `plan_cuts` once per profile. The kerf is 3 mm unless the user's saw
differs. Lengths are nominal, so add a few mm to a piece whose ends must be
squared. Read back:

- the buy list;
- each board's cuts and offcut, naming offcuts long enough to keep;
- the cost and the waste.

`lengths_not_used` says why a length was left out.

## 5. Stock and the trip

Run one `check_list` with every profile's `buy` lines and the rest of the
project's items. Then follow the shopping-trip skill from its step 5. If a
planned length is short or out of stock:

- offer another store from the ranking;
- or run `plan_cuts` again with a `max_length_mm` below that length, if it was
  the longest.
