# ADR 127 — Outdated Rising-Gods profiles and a server-side resync

- Status: accepted
- Date: 2026-12-06
- Decided by: owner (2026-12-06)
- Amends: ADR 044 (Rising-Gods lookup is read-only), ADR 048 / ADR 053 (Worker forwards GET only)

## Context

Staff could not add "Dinnatale" from the raid: the Rising-Gods search listed the character as a
level-80 paladin, but the profile page that the server reloads before storing anything (FR-7.4)
was a snapshot from level 30 that the profiler had never refreshed (`lastupdated` 0). The level
check of FR-7.1 failed, and the quick-add path turned every load error, also an unreachable
Rising-Gods, into "Bitte einen aktiven Rising-Gods-Charakter auswählen." Nobody could tell what
was wrong, and the only fix was to open the profile page in a browser, which makes the profiler
queue a resync (`POST /?profile=resync&id=<id>`).

## Decision

1. An Alliance profile page below level 80 is an outdated profile, not an unusable character.
   Every load path answers `422 profile_outdated` with a German explanation; an unreachable
   Rising-Gods answers `502 rising_gods_unavailable` from raid quick-add as well (FR-7.5, FR-7.7).
2. For a signed-in user, the server queues a Rising-Gods resync of that profile and tells the user
   to retry in one to two minutes. It does not wait for the queue. Visitors never cause a resync;
   their registration requests stay bounded by SC-028.
3. The server sends at most one resync per profile in 15 minutes and at most 20 in one hour, kept
   in memory (DR-9). A failed resync is logged with the profile ID only and keeps its slot.
4. The Worker forwards `POST /?profile=resync&id=<digits>` and nothing else besides `GET /`
   (SC-029).

## Consequences

- The level-80 rule and the reload before storing stay as they are; no data from a stale profile
  is stored.
- This is the first write the server makes at Rising-Gods. It is the same request the profile
  page sends to every visitor's browser.
- If the Go server is deployed before the Worker, the resync answers 405 through the Worker; the
  user then gets the outdated message without the retry hint until the Worker is deployed.
