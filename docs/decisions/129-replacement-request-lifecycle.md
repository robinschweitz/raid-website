# ADR 129: Replacement request lifecycle

Status: Accepted

## Context

A candidate search is only a recommendation. Automatically assigning the first result would remove player choice and make substitute fairness difficult to audit. A request must be separate from a seat assignment.

## Decision

The active raid workspace allows RAIDASSISTENT and higher with that raid's `AddAttendance` permission to create one active request for a non-bench seat and one active candidate. The candidate must be active, have an active character, be role-compatible, not already occupy another non-bench seat, and have a valid selected spec from their character, bench row or non-withdrawn raid signup. A guest with an active website login may be invited and answer online; the push service excludes guests because it only targets active MEMBER-or-higher accounts.

The request is stored separately and does not reserve or modify the roster seat. It records the target seat and its player/character snapshot, the candidate player/character/spec, creator, request timestamp and expiry timestamp.

The candidate has **15 minutes** to accept or decline. After the request transaction commits, the server sends the fixed push kind `replacement` to the invited candidate only, provided the candidate has an active login and at least MEMBER role. The notification text is exactly “Du wirst als Ersatz angefragt.” and opens the website overview containing the inbox. The actor is never notified. Push failures are logged and do not fail the request. When NEXT selects another candidate, the new candidate receives the same push.

The state machine is:

- `PENDING`: candidate may accept or decline before expiry;
- `ASSIGNED`: candidate accepted and the seat was transferred atomically;
- `DECLINED`: candidate declined;
- `LEAD_DECISION`: the 15-minute deadline passed; candidate responses are rejected;
- `CANCELLED`: the staff member with effective `AddAttendance` permission for the exact raid ended an expired request;
- `SUPERSEDED`: a staff member with effective `raidpermission.AddAttendance` permission for the exact raid chose the next candidate, creating a new 15-minute request for the same seat.

The server is authoritative for the deadline. The inbox read is read-only: it lists only pending, unexpired requests. The staff request list projects an expired pending request as `LEAD_DECISION` without persisting that transition. The status is written and audited only on a candidate response or staff decision. A late response writes the timeout transition and is rejected with HTTP 409.

Acceptance runs inside one SQLite write transaction. It re-checks the raid, seat snapshot, candidate activity/spec/role, candidate absence status and unwithdrawn loot. The existing raid-correction service updates the roster snapshot and audit record. Candidate bench rows are removed only through the raid-correction service. A bench row with unwithdrawn loot blocks the replacement with HTTP 409. Quick-add idempotency receipts are repointed to the final roster attendance row and are never deleted merely because a bench row was consumed. Request state and audit entries commit or roll back with these changes.

The replaced player's signup remains open, matching normal roster removal (FR-12.8). For a declined player in the roster, "Ersatz finden" opens the search for that seat. It replaces the shortcut "Auf die Bank setzen" of ADR 069 for staff who may search; benching stays available through the pencil (Owner 2026-12-31). The outgoing player is excluded from candidate results only for the selected seat, so the player remains eligible for other vacancies. The UI shows when the outgoing player has not declined. The roster change is audited once, as an ordinary roster correction; the request adds its own status entries, without player names (FR-30.4).

A candidate who repeats the answer that already closed the request (accepting an `ASSIGNED` request, declining a `DECLINED` one) gets the stored request back and nothing is written, so a retry after a lost response is safe. The opposite answer, or any answer to a request in another closed state, is rejected with HTTP 409 `replacement_conflict`.

Only a staff member whose effective `raidpermission.AddAttendance` permission applies to this exact raid may cancel an expired request or choose the next candidate. Admin actions also require the configured second factor. A legacy `raid_leaders` row alone is not an authorization source. A candidate may never extend their own deadline or assign themselves after expiry.

A directory candidate without an active website login is manual-only. A staff member with effective AddAttendance permission for the exact raid may assign that character directly to the target seat, but only when no live 15-minute response window is being bypassed. Admins must satisfy the MFA requirement. An expired request is first transitioned to `LEAD_DECISION`, audited, then closed as `CANCELLED` with the manual-assignment decision. The operation validates role/spec, active player and character, absence state, duplicate roster membership and target loot; it then uses the same correction transaction, bench loot checks, quick-add receipt repoint and audit rules as an accepted request. The outgoing signup stays open.

## Consequences

- A seat remains unchanged while a request is pending.
- A candidate can answer through the authenticated website inbox.
- Request and roster history remain auditable.
- The partial unique index on active request statuses prevents two active requests for one seat.
