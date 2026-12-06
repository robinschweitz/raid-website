# ADR 127: Staged replacement recommendations and roster integration

Status: Accepted

## Context

The raid workspace already has one persistent Ersatzbank flag on roster rows
(ADR 038). The replacement search must reuse that roster model and the existing
signup and absence data; it must not introduce a second bench concept or change
EP and roster snapshot rules.

## Decision

The active raid workspace offers staff a staged candidate search for one
vacancy. The initial candidate-query step remains read-only. The server derives candidates from:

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

Subsequent accepted extensions add history-based fairness, non-stacking buff/debuff coverage, manual directory search including registered guests, and an audited request/response lifecycle. A candidate request is distinct from the read-only search: it does not reserve a seat until the candidate accepts. See ADR 128 for the effect groups, ADR 129 for request state transitions and ADR 130 for Discord delivery.

## Consequences

- Search is derived from existing roster, signup, absence and directory data; it does not mutate those records.
- Replacement requests are persisted separately and do not reserve a seat while pending.
- Assignment uses the existing raid-correction transaction so the seat, bench row, snapshots and audit trail remain consistent.
- The request lifecycle and optional Discord transport are specified separately in ADR 129 and ADR 130.
