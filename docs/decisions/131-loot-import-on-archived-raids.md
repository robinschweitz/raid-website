# ADR 131 — Addon loot import on completed and archived raids

- Status: accepted
- Date: 2026-12-17
- Decided by: owner (2026-12-16, issue #274)
- Amends: ADR 045 (addon imports only into planned or open, unarchived raids)

## Context

Raid "ICC25-44" was archived before its loot was recorded. All 24 roster rows got the archive's
EP award, and every item then had to be entered by hand, although FR-13.11 already allows manual
loot on completed and archived raids and FR-16.5 corrects the EP award automatically. Only the
RaidLedger loot import was limited to planned or open, unarchived raids.

## Decision

1. The loot import (preview and apply) also accepts a COMPLETED raid, archived or not. Cancelled
   raids and archived raids that are not COMPLETED keep answering `409 raid_state`. The roster
   import stays limited to planned or open, unarchived raids (FR-20.5).
2. For an archived raid the apply needs a nonblank `reason` (`400 reason_required` before any
   write). The reason is stored on every award, kill, unclaimed entry, and EP correction.
3. Each award goes through `raidcorrection.SaveLoot`, so it books only the change in EP
   eligibility (FR-16.5) after its Enhanced cost (FR-14.5); the final balances equal those the
   same import would have produced before archiving.
4. EP corrections that the zero floor limits (FR-16.6) are collected for the whole import. Without
   `confirm_ep_shortfall` the import rolls back and answers `409 ep_shortfall` with every limited
   player; with it, the import commits and the audit records the points not taken (FR-16.8).
5. The archive times, the successor, and expired locks never change (FR-13.12).

## Consequences

- A raid archived too early can get its loot from RaidLedger like any open raid.
- `raidcorrection.WithShortfallCollector` lets a coordinator gather limited deductions of several
  corrections in one transaction.
