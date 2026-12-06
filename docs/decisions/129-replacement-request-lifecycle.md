# ADR 129: Replacement request lifecycle

Status: Accepted

## Context

A candidate search is only a recommendation. Automatically assigning the first result would remove player choice and make substitute fairness difficult to audit. A request must be separate from a seat assignment.

## Decision

The active raid workspace allows RAIDASSISTENT and higher with that raid's Roster permission to create one active request for a non-bench seat and one active candidate. The candidate must be active, have an active character, be role-compatible, not already occupy another non-bench seat, and have a valid selected spec from their character, bench row or non-withdrawn raid signup.

The request is stored separately and does not reserve or modify the roster seat. It records the target seat and its player/character snapshot, the candidate player/character/spec, creator, request timestamp and expiry timestamp.

The state machine is:

- `PENDING`: candidate may accept or decline before expiry;
- `ASSIGNED`: candidate accepted and the seat was transferred atomically;
- `DECLINED`: candidate declined;
- `LEAD_DECISION`: the five-minute deadline passed; candidate responses are rejected;
- `CANCELLED`: the assigned raid lead or an ADMIN ended an expired request;
- `SUPERSEDED`: the assigned raid lead or an ADMIN chose the next candidate, creating a new five-minute request for the same seat.

Every read of the request list/inbox and every response re-checks expiry. A pending request past its deadline is transitioned to `LEAD_DECISION`. No client-side timer is trusted for authorization.

Acceptance runs inside one SQLite write transaction. It re-checks the raid, seat snapshot, candidate activity/spec/role, candidate absence status and unwithdrawn loot. The existing raid-correction service updates the roster snapshot and audit record. The candidate's bench row and quick-add idempotency links are removed in the same transaction. The replaced player's matching signup is marked withdrawn so it cannot reappear as an open candidate. Request state and audit entries commit or roll back with these changes.

Only the assigned raid lead of that raid or an ADMIN may cancel an expired request or choose the next candidate. A candidate may never extend their own deadline or assign themselves after expiry.

A directory candidate without an active website login is manual-only. The assigned raid lead or an ADMIN may assign that character directly to the target seat, but only when no live five-minute response window is being bypassed. An expired request is first transitioned to `LEAD_DECISION`, audited, then closed as `CANCELLED` with the manual-assignment decision. The operation validates role/spec, active player and character, absence state, duplicate roster membership and target loot; it then uses the same correction transaction, signup withdrawal, bench cleanup and audit rules as an accepted request.

## Consequences

- A seat remains unchanged while a request is pending.
- A candidate can answer through the authenticated website inbox or the linked Discord account.
- Request and roster history remain auditable.
- The partial unique index on active request statuses prevents two active requests for one seat.
