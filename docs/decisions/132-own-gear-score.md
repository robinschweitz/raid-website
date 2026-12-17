# ADR 132 — Owners set their own gear score; a reload asks which value to keep

- Status: accepted
- Date: 2026-12-17
- Decided by: owner (2026-12-17, issue #203)
- Amends: ADR 109 (own specs, weekly reload), ADR 032 (corrections are Admin-only, for this one field)

## Context

Owners could already choose their character's specs (ADR 109), but the gear score came only from
the Rising-Gods profile, and only an Admin could correct a live character. A reload overwrote
any value silently.

## Decision

1. The owner (MEMBER or higher) may set the gear score of an own character, 0 to 10000, through
   the existing `PUT /api/v1/characters/{id}/specs` (optional `gear_score`, omitted = unchanged).
   Ownership is checked in the service transaction (SC-002); name, class, main flag, active,
   owner and Rising-Gods link stay Admin-only. The change is audited as `set_own_specs`.
2. `characters.gear_score_chosen_at` (migration 094) records a hand-set value.
3. A profile reload, by owner or Admin, that finds a hand-set value differing from the profile
   answers 409 `gear_score_choice_required` and changes nothing. The request repeats with
   `gear_score_choice` `keep` or `profile`. `profile` clears the mark.

## Consequences

Manual and profile values are never overwritten silently. A rejected or unanswered reload does
not use up the weekly limit (FR-6.15).
