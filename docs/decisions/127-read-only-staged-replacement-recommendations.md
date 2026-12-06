# ADR 127: Read-only staged replacement recommendations

Status: Accepted

## Context

The raid workspace already has one persistent Ersatzbank flag on roster rows
(ADR 038). The replacement search must reuse that roster model and the existing
signup and absence data; it must not introduce a second bench concept or change
EP and roster snapshot rules.

## Decision

The active raid workspace offers staff a read-only candidate search for one
vacancy. The server derives candidates from:

- the current raid's Ersatzbank roster rows;
- pending, non-withdrawn signups that have not already been accepted;
- the raid's absence state; and
- the central character directory for optional gear score.

A player with a DECLINED absence is excluded. A TENTATIVE player may be shown
but must carry an uncertainty warning. A non-bench character already in the
roster is not a free candidate. Withdrawn and accepted signups are not
pending candidates.

Results are ranked in three stages:

1. Exact requested class and spec.
2. Another role-compatible spec of the requested class.
3. Any role-compatible class.

Each result explains why it matches. If a minimum gear score is supplied,
unknown or lower gear score is a visible warning, not a silent exclusion. The
search does not assign a replacement or change any stored data.

The endpoint is occurrence-scoped and requires RAIDASSISTENT or higher with the
raid's Roster permission. The client presents a collapsed panel below the
existing roster and bench, using the established roster cards, class emblems,
badges and responsive layout.

The first version does not score raid-buff or debuff coverage, historical
replacement fairness, outside-guild guests, or availability not represented by
the current signup/absence data. These require explicit follow-up decisions and
separate implementation work. In particular, OQ-17 tracks the 3.3.5a buff/debuff
equivalence catalogue.

## Consequences

- No database migration or new persistent table is required.
- Existing Ersatzbank and per-raid roster snapshots remain unchanged.
- Recommendations are explanatory and read-only; the raid lead chooses and
  contacts a candidate using the existing workflow.
- Future request/response management, history weighting and Discord delivery
  can build on this candidate result without changing ADR 038.
