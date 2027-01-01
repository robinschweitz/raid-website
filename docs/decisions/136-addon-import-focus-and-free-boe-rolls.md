# ADR 136 — Addon import: focus rolls are MAIN, free BoE rolls are BOE

- Status: accepted
- Date: 2027-01-01
- Decided by: owner (2027-01-01)
- Amends: ADR 070 and ADR 135 (default methods of the loot import)

## Context

RaidLedger writes two more specs into its `RS2;LOOT` export: `fr` for a focus roll (range 101-200)
and `boe` for a free roll on a bind-on-equip item nobody wanted. The website knew only `ms` and
`os` and rolls up to 150, so it showed such lines as unreadable and staff had to enter the loot by
hand.

## Decision

1. `fr` is read with rolls up to 200 and only with the range 101-200, or without roll and range. It
   defaults to MAIN: a focus win counts as main-spec loot and never costs EP.
2. `boe` is read like an ordinary roll and defaults to BOE, which does not count as main spec.
3. Staff can still change the method in the preview. The other limits stay: 150 is the highest roll
   outside focus.

## Consequences

- A player with a focus win gets no archive EP award, like every main-spec win (FR-16.2).
- The website stores no separate focus method; the preview names the roll as "Fokus".
- The format does not change: the addon has written these values before. The addon is unchanged.
