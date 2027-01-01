# ADR 134: Game calendar sync and one roster slot per player

Status: Accepted. Amends ADR 033 (signups), ADR 037 (quick-add), ADR 045 and ADR 085 (invite export).

## Context

RaidLedger creates the raid's event in the WoW game calendar from the website's invite list. The list
only held the roster, the event carried no statuses, and answers given in the game never reached the
website. A player could also end up in one roster with two characters by accident, because only signup
acceptance enforced one character per player.

The first version of this change (October 2026) also removed a player from the roster and withdrew the
signup on "kann nicht". It was never merged. Since then the replacement search (ADR 129) needs exactly
that seat to find a substitute for it, and FR-12.11 says that an absence changes nothing else.

Owner decisions:

- 2026-10-20: website answers go into the calendar event with a status; a calendar acceptance becomes a
  pending signup, not a roster slot; calendar answers arrive through preview and apply.
- 2027-01-01: keep the calendar sync and the single slot per player; an absence does **not** change
  the roster, the bench, or signups, wherever it comes from.
- 2027-01-01: this repository never changes addon code. It only builds the website side, so that the sync
  works once the addon adds its part (robinschweitz/wow-addons#70).

## Decision

- **One slot per player** (FR-13.22). `raidcorrection` checks it when a row is added or changes its
  player, so every ordinary path is covered. It is not a unique index, because older rows, account
  merges, and character moves may hold two characters and must stay correctable.
- **Website to game** (FR-20.16). `RS2;INV` keeps its roster lines. With `?answers=1` five-field lines
  follow for answers without a slot. They are off by default, because the released RaidLedger reports
  each of them as a skipped line in chat. A rostered player who declined stays an ordinary roster line:
  the seat is theirs until staff replace or remove them.
- **Game to website** (FR-20.18). `RS2;CAL` is a new record type. Statuses that only the raid lead sets
  (`confirmed`, `standby`) and missing answers propose nothing. Signing up on behalf of a player is
  `raidsignup.SubmitForPlayer` (audit action `submit_for_player`).
- **Rights** (ADR 130). The import reuses existing actions instead of a new one, because it does nothing
  that they do not already allow.
- **Addon bundle** (FR-20.17). Unchanged. The addon part is described in the addon repository's issue.

## Consequences

- The sync is usable only after the addon repository has implemented it and a new version was synced.
  Until then the website names this requirement where the sync appears.
- After a refusal the raid lead still decides about the seat, usually with "Ersatz finden".
