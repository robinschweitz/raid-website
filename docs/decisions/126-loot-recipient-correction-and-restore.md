# ADR 126 — Loot recipient correction, restoring a withdrawal, catalog association after the raid

- Status: accepted
- Date: 2026-12-02
- Decided by: owner (2026-12-02)
- Amends: ADR 027 (catalog validation of loot corrections), ADR 032 (withdrawal is final)

## Context

In an old, archived raid the Lich King's crossbow had been recorded for the wrong player. The
correction form refused to change only the recipient: a recipient change counted as a new item
identity, so the form and the server asked for boss and item from the catalog again, which an
old raid without catalog association, or with loot from before the catalog, cannot give. The
only way left was "Loot zurückziehen", and a withdrawal could not be taken back. The owner asked
that the recipient can simply be corrected, that a withdrawal can be undone, that loot can be
recorded again in such a raid, and that the EP follow the usual rules.

## Decision

1. The recipient is not part of an award's item identity. A correction that keeps boss and item
   keeps the stored boss and item as they are, also for historical loot, and needs no new
   catalog choice. The new recipient must still stand in the raid roster (FR-14.3).
2. Staff can take back the withdrawal of a manual award
   (`POST /api/v1/raids/{id}/loot/{recordID}/restore`), under the raid-state and reason rules of
   FR-13.11 and FR-26.5. The award returns unchanged; its recipient must still stand in the
   roster. In a completed raid only the change in EP eligibility is booked (FR-16.5, FR-16.6).
   The withdrawal refunded no enhanced cost, so the restore debits none. The audit action is
   `restore`. Staff read the withdrawn awards of a raid with
   `GET /api/v1/raids/{id}/loot/withdrawn`; the raid page lists them with a "Rückgängig" button.
3. A completed raid, archived or not, may still get its catalog instance and size, but nothing
   else of its schedule; an archived raid needs a reason. Then loot can be recorded there.

## Consequences

- A mistaken withdrawal no longer needs a database fix.
- Kills are not touched by a restore; a kill removed after the withdrawal stays removed.
