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

## Decision

- **One slot per player** (FR-13.22). `raidcorrection` checks it when a row is added or changes its
  player, so every ordinary path is covered. It is not a unique index, because older rows, account
  merges, and character moves may hold two characters and must stay correctable.
- **Website to game** (FR-20.16, FR-20.17). `RS2;INV` keeps its roster lines and adds five-field lines
  for answers without a slot. Older addon versions report those lines as unreadable and go on, so the
  prefix stays. A rostered player who declined stays an ordinary roster line: the seat is theirs until
  staff replace or remove them. RaidLedger sets roster `CONFIRMED`, bench `STANDBY`, signup `ACCEPTED`,
  refusal `DECLINED`. The 3.3.5 calendar has no "tentative", so unsure players stay `INVITED`.
- **Game to website** (FR-20.18). `RS2;CAL` is a new record type. Statuses that only the raid lead sets
  (`confirmed`, `standby`) and missing answers propose nothing. Signing up on behalf of a player is
  `raidsignup.SubmitForPlayer` (audit action `submit_for_player`).
- **Rights** (ADR 130). The import reuses existing actions instead of a new one, because it does nothing
  that they do not already allow.
- **Invite rate.** The client sends at most one calendar invite about every 2 seconds and drops the
  rest (live run 2026-10-20 on a local test realm), so RaidLedger invites every 2.2 seconds and repeats
  a refused invite.

## Consequences

- Raid leads see website answers in the game calendar and bring calendar answers back by copy and paste.
- After a refusal the raid lead still decides about the seat, usually with "Ersatz finden".
- RaidLedger 2.12.1 contains this change. The addon repository needs the same change, otherwise the next
  `cmd/sync-addons` removes it (FR-20.15).
- The port to RaidLedger 2.12 was checked with the offline specs only, not in a game client.
