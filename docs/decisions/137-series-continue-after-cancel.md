# ADR 137 — A series continues after a cancellation and is ended by editing it

- Status: accepted
- Date: 2027-01-01
- Decided by: owner (2027-01-01)
- Amends: ADR 021, ADR 078

## Context

New raids of a series were created only when the series was saved or a raid was archived. A cancelled
raid is never archived. After two cancelled weeks a series had almost no upcoming raids left, and a
series without a planning window stopped completely. There was also no way to end a series on purpose.

## Decision

1. **Cancelling continues the series.** In the same transaction, the planning window is filled and one
   later occurrence is added for each cancelled raid inside it. Without a window, at least one
   upcoming raid remains.
2. **Every top-up counts cancelled raids this way**, also on save and archive. Counting upcoming raids
   keeps this stable: cancelling, undoing, and cancelling again adds only one raid. Undoing a
   cancellation does not remove the added raid.
3. **A series ends only by editing it.** An ADMIN sets or clears "Serie beendet"
   (`raid_series.ended_at`). An ended series gets no new raids; planning it answers
   `409 series_ended`. Existing raids stay, and archiving the last one creates no successor.

## Consequences

- If the next date cannot be computed (for example a start time lost to a clock change), the
  cancellation is rejected with the series error, like archiving.
- Series that already ran dry are filled at the next save, archive, or cancellation.
