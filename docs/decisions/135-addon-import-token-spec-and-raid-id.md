# ADR 135 — Addon import: tokens keep their spec, the raid ID is ignored

- Status: accepted
- Date: 2027-01-01
- Decided by: owner (2027-01-01)
- Amends: ADR 028 and ADR 070 (armor tokens default to SECOND), ADR 045 (warning about another raid ID)

## Context

RaidLedger records for which spec an armor token was won. The loot import ignored this and
suggested SECOND for every token, so tokens won for the main spec were stored as second spec unless
staff corrected each row. ADR 028 chose SECOND so that a token never costs the archive EP award, but
that rule is checked separately: tokens are left out there whatever their method is.

The loot and roster exports also carry the website's raid ID. RaidLedger refused to export without
it, and the import warned when it differed. Staff open the raid before they import, so the ID adds
work and no information.

## Decision

1. An enhanced range still means ENHANCED. Otherwise the recorded spec decides, also for tokens:
   `ms` is MAIN, `os` is SECOND. Only a token without a recorded spec stays SECOND.
2. The loot and roster imports ignore the raid ID in the header. The opened raid is the target.
3. The header keeps its field, so the formats stay RS1 and RS2. An addon without an ID writes `0`.
   Every website version reads that; versions before this decision only show a warning.
4. The calendar import (ADR 134) keeps its check: there the ID belongs to the calendar event and
   nobody types it.

## Consequences

- A main-spec token shows as main spec and does not change the archive EP award.
- Loot that was already imported does not change. Staff can correct its method by hand.
- Nothing warns when an export is pasted into the wrong raid. The preview still shows every line, and
  recipients who are not in that raid's roster cannot be imported.
- RaidLedger can drop its raid ID field; that change is made in the addon repository.
