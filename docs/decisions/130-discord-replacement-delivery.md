# ADR 130: Discord account linking and replacement delivery

Status: Accepted

## Context

Discord is a delivery channel, not an authorization source. A Discord button must not be able to assign a character without proving that the Discord user is linked to an active website account and is the candidate stored on the request.

## Decision

Discord support is optional. The bot is enabled only when the token, application ID, guild ID and Ed25519 public key are all configured. Missing or partial configuration leaves Discord disabled and does not prevent the website from starting.

A signed-in player creates a one-time random link code in the account security page. Only its SHA-256 digest and a 15-minute expiry are stored. The player runs the guild slash command `/link` with that code. A successful link consumes the digest and stores the Discord user ID on the player record. A unique index prevents one Discord user from being linked to multiple player accounts.

Discord interaction requests are accepted only after validating the Ed25519 signature over the timestamp followed by the raw request body. Timestamps outside the five-minute replay window are rejected. The interaction user ID is resolved to the linked active player, then the same replacement request service used by the website inbox handles accept/decline. Discord itself never writes a roster row.

When a request is created, a linked candidate receives a direct message with Annehmen/Ablehnen buttons. A website candidate without a Discord link can still answer through the website inbox. A player without an active website login remains manual-only in directory search and cannot receive a direct response request.

## Consequences

- Discord secrets and link-code digests are never returned by the player API.
- Discord failure does not roll back a replacement request or prevent website use.
- Website and Discord use the same expiry, candidate identity and atomic assignment checks.
- Discord remains a transport; the website request record is the source of truth.
