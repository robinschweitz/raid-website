# Requirements — raid-website

This file owns WHAT the system must do. It describes the behaviour of version 1.0.87
(2026-11-08). It was first derived on 2026-10-22 from the owner's original brief (the pre-2026-10-22 `AGENTS.md`), `docs/decisions/*.md`, and the code. The text in
parentheses after a requirement names its source decision. The ADRs keep the reasons; this
file keeps the current rule. If code and an ADR disagree, the item is in `## Open Questions`.
A requirement marked "Owner 2026-10-22" is a decision from the owner's question and review pass. It is not
implemented yet when it differs from the code.

## Required Requirement Inputs

- Project purpose: Manage the raids of the World of Warcraft (WotLK 3.3.5a) guild "Bratwurst des Schicksals" on the Rising-Gods realm: raid planning and signups, rosters, loot, Enhance Points (EP), item locks, armor tokens, wishlists, polls, and the Shadowmourne questline.
- Primary users / actors: Visitor (no session); GUEST; MEMBER; RAIDASSISTENT; RAIDLEADER; ADMIN; the in-game addons RaidLedger and RaidWishlist (through copy and paste); the Rising-Gods profiler (external system).
- Core workflows: Register with a code; sign up for a raid or report an absence; build the raid roster; record loot during or after the raid; archive the raid (award EP, expire locks, schedule the successor); correct history with an audit trail; maintain a wishlist and export it to RaidWishlist; exchange invite, roster, and loot data with RaidLedger.
- Business objects / data entities: Player (account); Character (Charakter); Guild rank; Raid group; Raid series; Raid; Signup (Anmeldung); Absence (Absage / Unsicher); Attendance row (Aufstellung, Ersatzbank); Loot award; Unclaimed loot; EP transaction; Item lock; Wishlist item; Poll and vote; Registration request and code; Shadowmourne entry and raid task; Recruitment template (Gesuchtext); Boss order; Boss kill; Audit entry; Loot catalog (bundled, read-only).
- External integrations: Rising-Gods profiler `db.rising-gods.de` (character lookup), optionally through a guild-owned Cloudflare Worker; RaidLedger and RaidWishlist addons (text formats RS1, RS2, WL2; bundled downloads).
- Authentication / roles: Local accounts with password; optional TOTP, recovery codes, and WebAuthn security keys; cookie session. Roles in ascending order GUEST < MEMBER < RAIDASSISTENT < RAIDLEADER < ADMIN. A higher role has all powers of a lower role. "Staff" means RAIDASSISTENT and higher.
- Regulatory or privacy constraints: The owner treats the EU GDPR (DSGVO) as applicable and is the responsible person. A legal review of the privacy page is recommended and has not happened.

## Functional Requirements

- **FR-GEAR-1** A signed-in player of any role can use the V17 BiS planner to manage browser-local character/spec checklists and preview checked equipment on a 3.3.5 character. The website planner does not offer backup import or export. Every planner and model request requires a session. No game data is bundled.
- **FR-GEAR-2** The planner offers only the account's active website characters (main first), with a shortcut from the owner's character profile. A member may add an outstanding item with a known item ID to that character's existing wishlist under FR-19.1. Normal and heroic IDs must remain distinguishable. Already wished items must not be added again.
  A member may also remove the specific wished variant directly in the planner, including after marking it owned; removing a wish does not change ownership or another variant.
- **FR-GEAR-3** When opening a linked character, the preview uses the race from that Rising-Gods profile in preference to any local preview setting. Without a usable profile race the planner remains available with manual race selection.

### 1. Access and roles

- **FR-1.1** Every permission in this file MUST be enforced by the server (SC-001). (ADR 010)
- **FR-1.2** The system MUST let a visitor without a session read only these API resources: the raid list, the player list, the poll list, the attendance of a raid, the raid leaders of a raid, the EP balance list and the EP pool list (FR-16.9), the statistics, the privacy contact, the addon list, the addon downloads, and the Rising-Gods character search. (ADR 067, 085, 044, 110; Owner 2026-10-22, OQ-6)
- **FR-1.3** The public player list MUST show only ID, name, guild rank, and active state. It MUST NOT show login names. (ADR 067, 084)
- **FR-1.4** The system MUST let a visitor open the pages `/`, `/anleitung` (with its chapters, FR-28.6), `/addons`, `/kontosicherheit`, `/statistics`, `/punkte`, and the privacy page `/datenschutz` without a session. (ADR 083, 085, 092; Owner 2026-10-22, OQ-6 and OQ-9)
- **FR-1.5** The system MUST require a session for all other reads. (ADR 067)
- **FR-1.6** The system MUST reject a request with a role that is too low with HTTP 403. It MUST reject a request without a session on a protected endpoint with HTTP 401. (ADR 010)
- **FR-1.7** These reads MUST require RAIDASSISTENT or higher: the archive preview, the recruitment template, and the wishlist interests of a raid. (ADR 068, 069)
- **FR-1.8** These reads MUST require ADMIN: the audit log, the registration requests and codes, the player-account overview, and the personal-data export (FR-30.7). (ADR 074, 084)
- **FR-1.9** The system MUST store the role of each player. Only an ADMIN can change a role. (ADR 010)
- **FR-1.10** The player list page `/players` MUST be offered only to RAIDASSISTENT and higher, in the Administration section of the navigation; other roles get a note instead of the list. Player profiles MUST stay readable for every signed-in user, reached through `/punkte` and the own name. The API player list stays public (FR-1.2). (Owner 2026-11-03, ADR 111)

- **FR-1.11** An ADMIN MUST be able to restrict individual RAIDASSISTENT and RAIDLEADER accounts by raid scope and action: signups and roster, reading absence notes, loot and EP, and planning and completion. Existing accounts MUST retain their current access until configured. The server MUST enforce the effective rights. (Owner 2026-11-19; #246, ADR 122)
- **FR-1.12** The permission manager MUST show the effective rights and their source both by player and by raid. The raid's own leader list takes precedence over the series' inherited leaders for that occurrence. (Owner 2026-11-19; #246)
- An ADMIN MUST be able to compare and edit the scope and allowed tasks of active raid staff centrally, without opening a raid, and inspect permissions and substitutes for a selected raid from the same page. (FR-1.12; Owner 2026-11-20)
- The same page MUST let an ADMIN inspect and change the ordered leaders of a raid series for newly created occurrences (FR-9.1, FR-10.17).
- **FR-1.13** An ADMIN manages all assignments. A RAIDLEADER assigned to a raid MAY designate a substitute for that occurrence only and MUST NOT delegate permissions they do not hold there. (Owner 2026-11-19; #246; recipient eligibility: OQ-16)

- **FR-1.14** The central series view MUST show and edit the per-task series exceptions decided in OQ-17. The server MUST apply them to occurrence checks, series planning and the ceiling for delegated actions, and audit changes. Removing an exception MUST restore inheritance.
- **FR-1.15** Raid staff operations MUST be separately assignable rather than requiring an entire task group. The existing scope, series exceptions and occurrence delegation apply to individual actions. Existing grants MUST neither broaden nor narrow during migration: each former group becomes exactly the actions whose operations it guarded (signups and roster; absence notes; loot and EP, including kills, unclaimed loot, withdrawn-loot restore and raid wishlists; planning and completion, including the recruitment template and raid leaders). The UI groups the actions under these four headings. (Owner 2026-11-26 and 2026-12-13; ADR 130)

### 2. Authentication and sessions

- **FR-2.15** An ADMIN with MFA may start a read-only player view and explicitly switch to ordinary player actions. The view must visibly identify the represented player and offer a return to the Admin. Voting, account security, permission management and staff actions must not be delegated. Changes must identify both participants in the audit trail. (Owner 2026-11-19; #247)

- **FR-2.1** A user MUST log in with a username and a password. (ADR 010)
- **FR-2.2** The system MUST reject a new or changed password that does not meet the password policy (SC-005). (ADR 046)
- **FR-2.3** The system MUST temporarily block login for a username and client address after repeated failed attempts, and a client address after too many failed attempts for any usernames (limits: SC-008, SC-043). (ADR 046, 093; Owner 2026-10-23, OD-010)
- **FR-2.4** A successful login MUST start a session. The session MUST end at its maximum lifetime (SC-018). (ADR 010)
- **FR-2.5** The system MUST treat an unknown or expired session as no session, not as an error. (ADR 010, 020)
- **FR-2.6** Logout MUST end the session. (ADR 010)
- **FR-2.7** A logged-in user MUST be able to change the own password. (ADR 046)
- **FR-2.8** The system MUST reject a state-changing request without a valid CSRF token, with or without a session cookie and whatever other headers it has (mechanism: SC-019). (ADR 046; Owner 2026-10-22, OQ-5 and OD-009)
- **FR-2.9** An inactive account MUST NOT log in. (ADR 020)
- **FR-2.10** At startup, the system MUST create the first ADMIN from the configured bootstrap credentials if the account does not exist. It MUST NOT change an existing account. (ADR 020)
- **FR-2.11** The `/login` page MUST send a logged-in user to the overview. (ADR 081)
- **FR-2.12** A session that has not been used for the idle time in SC-018 MUST end. The user MUST log in again. (Owner 2026-10-22, OD-008)
- **FR-2.13** Changing the own password MUST log out all other devices of the user and MUST keep the current device logged in. (Owner 2026-10-22, OD-001)
- **FR-2.14** When an ADMIN changes a player's password, login name, or role, all sessions of that player MUST end. (Owner 2026-10-22, OD-001)

### 3. Multi-factor authentication

- **FR-3.1** MFA MUST be optional for each account. An account without MFA MUST log in with the password only. (ADR 046)
- **FR-3.2** A user MUST be able to set up, enable, and disable authenticator-app TOTP with six-digit codes. (ADR 046)
- **FR-3.3** Enabling TOTP MUST show a set of recovery codes one time. Each recovery code MUST work one time only (SC-013). (ADR 046)
- **FR-3.4** A user MUST be able to register and remove WebAuthn/FIDO2 security keys. (ADR 046)
- **FR-3.5** For an account with MFA, a correct password MUST start an MFA challenge and MUST NOT start a session. The session MUST start only after a valid second factor. (ADR 046)
- **FR-3.6** An MFA challenge MUST expire after a short time (SC-010). (code; Owner 2026-10-22, review)
- **FR-3.7** The login response MUST list only the factors that the account has configured. The UI MUST show only these factors. (ADR 047)
- **FR-3.8** If the account has a security key and the browser supports WebAuthn, the UI MUST offer the security key first. Code login MUST stay available as a fallback only when the account has TOTP or recovery codes. (ADR 047)
- **FR-3.9** After too many wrong codes in one MFA challenge (SC-011), the user MUST start again with the password. (Owner 2026-10-22, OD-002)
- **FR-3.10** An ADMIN without MFA MUST set up TOTP or a security key before using any Admin function (SC-040). (Owner 2026-10-23, OD-012)
- **FR-3.11** Losing an MFA factor MUST be handled as follows, for every role: a user who still has another factor or an unused recovery code (FR-3.3) MUST log in with it and MAY replace the lost factor; a user who has none MUST get a password reset (FR-5.8), which removes all MFA; an ADMIN after such a reset falls under FR-3.10 again. Getting the ADMIN role, by role change or bootstrap, also falls under FR-3.10. When the only ADMIN loses access, the server operator MUST be able to create a reset code for that player with a command on the server (SC-051). (Owner 2026-10-23, OD-019)
- **FR-3.12** A signed-in user without TOTP or a security key MUST see a thin reminder under the top bar that links to the public page `/kontosicherheit`; recovery codes alone do not count. The reminder MUST disappear as soon as a factor is enabled, MAY be hidden for the browser session, and MUST show nothing when the MFA status cannot be loaded. Every figure on `/kontosicherheit` MUST cite a published source. `/players/{id}/konto` MUST open the account tab of that profile. (ADR 092)

### 4. Registration and character claiming

- **FR-4.1** A visitor MUST be able to request registration only for a Rising-Gods profile character. The system MUST NOT accept a manual character name. (ADR 040)
- **FR-4.2** The system MUST reject a registration or claim request with HTTP 409 `registration_request_exists` when a request for the same profile is PENDING, APPROVED, or CONSUMED. A REJECTED request MUST NOT block a new request. (ADR 055)
- **FR-4.3** An ADMIN MUST be able to list requests, reject a request, create a single-use code for a request, mark a code as sent, and revoke an unused code. (ADR 040)
- **FR-4.4** A registration code MUST expire after its lifetime (SC-013). (ADR 040)
- **FR-4.5** Redeeming a new-account code MUST create a MEMBER account, create or link the character, start a session, and consume the code. A login is attached to an existing player who has none when that player owns the requested Rising-Gods profile or, as a fallback, a character with the same name; the name fallback applies only when the ADMIN confirmed that player while creating the code (FR-4.3, SC-049). A GUEST player who gets a login this way MUST become MEMBER; a higher role stays. (ADR 040, 084, 103; Owner 2026-10-22, OQ-3; Owner 2026-10-23, OD-016; Owner 2026-10-25)
- **FR-4.6** A logged-in user MUST be able to claim a Rising-Gods character. A MEMBER or higher MUST get the character at once, without a code, when it is free: no character holds that profile or that name, or the one that does belongs to the user. A character of any other player, with or without a login, MUST NOT be taken at once. The claim MUST reload the profile (FR-7.4), MUST be audited, and MUST be rejected with HTTP 409 `registration_request_exists` while another request for the profile is open (FR-4.2). Otherwise, and always for a GUEST, the claim MUST create a request that an ADMIN answers with a claim code; when the character belongs to another player, the user MUST be told to contact an ADMIN; redeeming that code MUST link or move the character to the user. Only the first login needs a registration code. (ADR 040, 116; Owner 2026-11-17)
- **FR-4.7** A claim MUST NOT change existing raid roster snapshots. (ADR 040)
- **FR-4.8** The first Rising-Gods talent build MUST become the main spec. The second build MUST become the second spec when it exists. (ADR 040)
- **FR-4.9** The admin request list MUST show the linked player, login, and date after a code is redeemed. (ADR 084)
- **FR-4.10** The system MUST NOT change the role of existing GUEST accounts (players who already have a login) automatically. An ADMIN promotes them (FR-1.9). A player without a login who gets one from a registration code follows FR-4.5. (Owner 2026-10-22, OQ-3; Owner 2026-10-25, ADR 103)

- **FR-4.11** The Admin registration UI MUST show existing code status and validity, explain why plaintext is not recoverable, and offer replacement issuance and revocation using the existing authorized actions. (ADR 106; Owner 2026-10-23)
- **FR-4.12** The Admin request list MUST name the player who made a claim request, linked to the player's profile. (Owner 2026-11-17, ADR 116)

### 5. Players and accounts

- **FR-5.1** An ADMIN MUST be able to create a player and set the login name, password, and role of a player. (ADR 010)
- **FR-5.2** An ADMIN MUST be able to see for each player the role, login name, characters, and account origin `REGISTERED`, `ADMIN`, or `NONE`. (ADR 084)
- **FR-5.3** An ADMIN MUST be able to merge an active source player into a different target player. The merge MUST require a reason. (ADR 050, 056)
- **FR-5.4** An account merge MUST keep the password, role, and MFA of the target. It MUST end all sessions and remove all MFA data of the source. (ADR 050)
- **FR-5.5** An account merge MUST move all records of the source, including EP transactions, to the target. Then it MUST delete the source permanently. (ADR 056)
- **FR-5.6** An account merge MUST be rejected when both players have an active lock for the same item in the same raid. (ADR 050)
- **FR-5.7** For a duplicate poll vote or quick-add request key, the merge MUST keep the entry of the target. (ADR 056)
- **FR-5.8** A player who lost their password MUST get a one-time reset code from an ADMIN, sent in game to their main character, valid for 72 hours. Redeeming it MUST let them set a new password and MUST remove their MFA so they can set it up again (SC-042). (Owner 2026-10-23, OD-014)
- **FR-5.9** The system MUST keep at least one active ADMIN: a change that would remove the last one MUST be rejected (SC-047). (THREAT_MODEL T-044)

### 6. Characters

- **FR-6.1** A player MAY own more than one character. Each character MUST have a class, a main spec, and an optional second spec. (owner brief)
- **FR-6.2** A character MAY carry a "main" flag. The flag MUST NOT be unique for a player. (owner brief)
- **FR-6.3** Character names MUST be changeable. The system MUST keep a name history. The system MUST NOT require globally unique character names. (ADR 013)
- **FR-6.4** Interactive creation of a character MUST use a loaded Rising-Gods profile for name, class, and specs. (ADR 042)
- **FR-6.5** The system MUST NOT link one Rising-Gods profile to two players. (ADR 042)
- **FR-6.6** Only an ADMIN MUST be able to create or edit a live character outside raid quick-add, except the owner's own specs and gear score (FR-6.16, FR-6.17) and own profile reload (FR-6.15). Edits MUST be audited and MUST write the name history. (ADR 032, 109)
- **FR-6.7** An ADMIN MUST be able to move a character to another existing player. The move MUST also move the wishlist and the player reference of every roster row of that character, also in archived raids. (ADR 090, 091)
- **FR-6.8** A character move MUST NOT move loot, EP transactions, item locks, or signups. (ADR 091)
- **FR-6.9** A character move MUST be rejected when the target player already has the character in the same raid roster. (ADR 091)
- **FR-6.10** An ADMIN MUST be able to merge a duplicate character into a correct character of the same player, with a reason. The merge MUST move references and stored name snapshots, store a name alias, and delete the source. (ADR 051, 056)
- **FR-6.11** A character merge MUST be rejected when both characters have records for the same raid or the same wishlist item. (ADR 051)
- **FR-6.12** A character merge MUST NOT change or recreate EP transactions. (ADR 051)
- **FR-6.13** An ADMIN MUST be able to retry the Rising-Gods link of a character. The retry MUST load the profile `eu.rising-gods.<name>` directly and MUST NOT run a list search. (ADR 052)
- **FR-6.14** An ADMIN MUST be able to reload the Rising-Gods profile data of a linked character at any time. (code; Owner 2026-10-22, review)
- **FR-6.15** The owner of a linked character, MEMBER or higher, MUST be able to reload its Rising-Gods profile at most once per 7 days per character; an earlier attempt MUST give HTTP 409 `profile_reload_too_soon` and change nothing. Every reload, also by an ADMIN, MUST record its time and MUST be audited. (Owner 2026-11-03, ADR 109)
- **FR-6.16** The owner of a character, MEMBER or higher, MUST be able to set its main spec and second spec to valid specs of its class; the second spec is optional and MUST differ from the main spec. The change MUST be audited. After the owner has set the specs, a profile reload (FR-6.14, FR-6.15) MUST keep them and update only name and gear score. (Owner 2026-11-03, ADR 109)
- **FR-6.17** The owner of a character, MEMBER or higher, MUST be able to set its gear score, an integer from 0 to 10000, together with the specs of FR-6.16; omitted means unchanged, a value outside the range MUST be rejected with HTTP 422 `invalid_gear_score`, and nothing changes on any error. The system MUST remember that the value was set by hand. A profile reload (FR-6.14, FR-6.15) that finds a hand-set gear score differing from the profile's MUST answer 409 `gear_score_choice_required` with both values and MUST change nothing (no reload time, no audit entry) until the request names `keep` (keep the own value and its mark; name and the rest update) or `profile` (take the profile's value and clear the mark). Without a hand-set value, or with equal values, the reload works as before. (Owner 2026-12-17, ADR 132, #203)

### 7. Rising-Gods lookup

- **FR-7.1** Interactive lookup MUST accept only Alliance characters of level 80. (ADR 044)
- **FR-7.2** The lookup MUST accept a character name or a Rising-Gods profile URL. (ADR 044)
- **FR-7.3** The system MUST query Rising-Gods only for a user request. It MUST NOT warm a cache in the background. The resync of FR-7.7 is the only write the system makes at Rising-Gods. (ADR 049)
- **FR-7.4** The system MUST load the selected profile again before it stores a character. (ADR 044)
- The GearScore calculation MUST use the occupied inventory positions for main-hand and off-hand weighting, including when both weapons are two-handed.
- **FR-7.5** When Rising-Gods is unavailable, the system MUST answer with HTTP 502 `rising_gods_unavailable` (error content: SC-023). (ADR 049, 053)
- **FR-7.6** The system MUST limit how many Rising-Gods searches a visitor without a session can start per time period. Registration requests count toward the same limit. Logged-in users MUST NOT be limited. The limit value is owned by `SECURITY.md` (SC-028). (Owner 2026-10-22, review)
- **FR-7.7** When the reload of FR-7.4 finds an Alliance profile whose profile page is not level 80 (Rising-Gods can list a character as level 80 in its search while the profile page still shows an older snapshot), the system MUST answer with HTTP 422 `profile_outdated` and a German message that asks to update the profile at Rising-Gods. For a signed-in user the system MUST queue a resync of that profile at Rising-Gods (limits: SC-027) and the message MUST ask to retry in one to two minutes; a visitor MUST NOT cause a resync. An unreachable Rising-Gods MUST answer as in FR-7.5, also from raid quick-add (FR-13.5). Other unusable profiles keep their existing errors. (Owner 2026-12-06, ADR 127)

### 8. Guild configuration

- **FR-8.1** An ADMIN MUST be able to create and edit guild ranks and raid groups. The system MUST NOT use fixed ranks or groups. (ADR 009)
- **FR-8.2** An ADMIN MUST be able to set the boss order of an instance. The request MUST contain every boss of the instance once, else HTTP 422 `boss_order_invalid`. (ADR 088)
- **FR-8.3** Boss lists and the loot of a raid MUST follow the boss order. Bosses without a position MUST follow in catalog order. (ADR 088)

### 9. Raid series and planning

- **FR-9.1** An ADMIN MUST be able to create and edit a raid series with name, one or more raid leaders (existing players, each once, in order), weekdays, week interval, local start time (server time, always `Europe/Berlin`), name template, next number, instance, size, planning window, EP pool, and EP award (FR-16.10). The timezone MUST NOT be configurable; another sent value MUST be rejected. (ADR 021, 034, 078, 112, 113, 114)
- **FR-9.2** The system MUST NOT create a default series or schedule. (ADR 021)
- **FR-9.3** A name template MUST support `{number}`, `{name}`, `{date}`, and `{week}`. An empty template MUST give the series name. (ADR 034)
- **FR-9.4** Recurrence weeks MUST count from the local Monday week of the current raid. (ADR 021)
- **FR-9.5** The local start time MUST stay the same across daylight-saving changes. A local time that does not exist or exists twice MUST give an error. (ADR 021)
- **FR-9.6** Staff MUST be able to plan all missing occurrences of a series up to a chosen date. (ADR 078)
- **FR-9.7** With a planning window above 0 weeks, the system MUST create missing occurrences when the series is saved and when a raid of the series is archived or cancelled, and MUST add one later occurrence for each cancelled one inside the window. Cancelling a raid MUST leave at least one upcoming raid in its series, also without a planning window. (ADR 078, 137; Owner 2027-01-01)
- **FR-9.8** Planning MUST continue from the latest raid of the series, MUST skip past dates, and MUST NOT change existing raids. (ADR 078)
- **FR-9.9** The system MUST reject planning more than 520 weeks ahead. (ADR 078)
- **FR-9.10** Each raid that the system creates from a series MUST open signups at once. (ADR 078)
- **FR-9.11** Only an ADMIN MUST be able to end a series, by editing it, and to resume it there. An ended series MUST NOT get new occurrences from saving, planning, archiving, or cancelling; planning it (FR-9.6) MUST give HTTP 409 `series_ended`. Its existing raids MUST stay unchanged and can still be archived. (Owner 2027-01-01, ADR 137)

### 10. Raid lifecycle

- **FR-10.1** Staff MUST be able to create a raid with an instance, a size, an optional series, an optional scheduled start, the raid leaders (FR-10.17), and an EP pool and award (FR-16.11). The form MUST prefill leaders, pool, award, instance, and size from the chosen series. (ADR 021, 114)
- **FR-10.2** With a series, a sent name MUST win; without one the system MUST take the raid name from the series template. A raid created from a series MUST consume the template counter either way. Without a series, the name MUST be given, else `name_required`. (ADR 035, 114)
- **FR-10.3** A raid MUST have one status: PLANNED, OPEN, COMPLETED, or CANCELLED. (owner brief)
- **FR-10.4** Staff MUST be able to cancel a raid that is not archived, completed, or cancelled, and to take it back (FR-10.18). A cancelled raid MUST NOT get EP. Cancelling MUST expire the active item locks of the raid (FR-17.6) and MUST continue its series (FR-9.7) in the same transaction. (ADR 015, 137; Owner 2026-10-22, OQ-2)
- **FR-10.5** Staff MUST be able to set the series and scheduled start of an active raid. The name MUST be editable for every active raid, with or without a series. (ADR 021, 114)
  A COMPLETED raid MUST still accept its catalog instance and size, and no other schedule change; an archived raid MUST require a reason (FR-26.5). (Owner 2026-12-02, ADR 126)
- **FR-10.6** "Archivieren" MUST be the only final action. It MUST set COMPLETED, the completion time, and the archive time together. (ADR 021)
- **FR-10.7** Archiving MUST be rejected when the raid has no series, no scheduled start, or an incomplete roster. Then no record MUST change. (ADR 021, 022)
- **FR-10.8** In one transaction, archiving MUST award EP (FR-16.2), expire unused item locks, and link or create the next occurrence. (ADR 021)
- **FR-10.9** Archiving MUST be idempotent. A repeated request MUST NOT award EP twice or create a second successor. (ADR 021)
- **FR-10.10** The successor MUST be the first occurrence after the scheduled start and after the archive time. An existing PLANNED or OPEN occurrence MUST be reused without change. A cancelled occurrence MUST be skipped. A completed, archived, or differently linked occurrence MUST give a conflict. (ADR 021, 078)
- **FR-10.11** Staff MUST get an archive preview with each roster player's current EP in the raid's pool, the EP to award, and the reason. The preview MUST NOT change data. (ADR 069)
- **FR-10.12** On archive, staff MAY exclude roster players with a DECLINED absence from the EP award. Any other excluded player MUST give HTTP 400 `invalid_exclusion`. (ADR 069, 082)
- **FR-10.13** The archive dialog MUST preselect "no EP" for each declined roster player. (ADR 069)
- **FR-10.14** Archived raids MUST stay visible as history. (ADR 021)
- **FR-10.15** Archiving a raid that was COMPLETED before this rule MUST only set the archive time. It MUST NOT award EP or start a series chain. (ADR 021)
- **FR-10.16** Cancelling and archiving a raid MUST need a confirmation (which actions: `DESIGN.md` "Interaction & Rendering Safety"). (ADR 069)
- **FR-10.17** A raid MUST have one or more raid leaders (Raidleitung). A raid created from a series MUST get the series' leaders (FR-9.1); a raid created by hand with another first leader keeps it first and gets the series' other leaders after it; leaders chosen on the new-raid form MUST replace the series' list. Changing a series MUST NOT change existing raids. Staff MUST be able to set the list under the raid-state rules of FR-13.11, also for archived raids, and with the reason rule of FR-26.5: active players, each once, at least one. Raid leaders MUST NOT grant permissions. The change MUST be audited. Everyone, also without a session, sees all raid leaders on the overview; the raid page shows them too. (Owner 2026-11-03, ADR 109, 110, 112)
- **FR-10.18** Staff MUST be able to take back the cancellation of a cancelled, unarchived raid, also after its scheduled start. The raid MUST get the status it had before the cancellation (PLANNED when that is unknown). Item locks that the cancellation expired MUST stay expired. The undo MUST need a confirmation and MUST be audited. Another raid MUST give HTTP 409 `raid_not_cancelled`. (Owner 2026-11-14, ADR 115)

### 11. Current raid and dashboard

- **FR-11.1** "Aktueller Raid" MUST open the most recently started raid that is still PLANNED or OPEN and not archived; otherwise it MUST open the soonest future PLANNED or OPEN raid that is not archived. Completed, cancelled and archived raids MUST NOT be selected. A raid with no real or scheduled start MUST NOT be selected. If none qualifies, the answer MUST be HTTP 404 `no_current_raid`. (ADR 088 amended by ADR 094; Owner 2026-10-23)
- **FR-11.2** The dashboard MUST show an active raid with a start time in the past as "Läuft" until staff archives it. This MUST NOT be a stored status. (ADR 034)
- **FR-11.3** For MEMBER and higher, the overview MUST show the next four raids that have not started, with the user's status and actions to sign up with the main character, to decline, and to take back a decline. A roster row of one of the user's characters MUST show the status as accepted with that character, also when the user never signed up (staff added it directly). (ADR 081, ADR 097)
- **FR-11.4** The dashboard MUST show the encounters of the configured instance; kill progress follows FR-29.4. (ADR 030; Owner 2026-10-22, OQ-7)
- **FR-11.5** The UI MUST NOT show invented data: progression, RSVP rates, notifications, or performance numbers. (ADR 026)

### 12. Signups and absences

- **FR-12.15** Signup responses MUST expose absence reasons (DECLINED and TENTATIVE) only to RAIDASSISTENT, RAIDLEADER and ADMIN. Other signed-in users see the status without the note, including for their own absence. (Owner 2026-11-19; ADR 121)

- **FR-12.1** Staff MUST be able to open and close signups of a raid. (ADR 033)
- **FR-12.2** Signups MUST be open only when enabled, the raid is active and not archived, and the server time is before the scheduled start. (ADR 033)
- **FR-12.3** MEMBER and higher MUST be able to sign up one or more own characters, each with one or more valid specs of its class; the form offers the character's main and second spec. A signup MUST NOT change the saved specs of the character. (ADR 033, 109)
- **FR-12.4** While signups are open, the player MUST be able to edit or withdraw pending choices. The player MUST NOT edit or withdraw an accepted choice. (ADR 033)
- **FR-12.5** Staff MUST be able to accept one character per player with one of its signed-up specs, by default the first. A spec that was not signed up MUST be rejected. Acceptance MUST create the roster row with name, class, spec, and the role of the spec. (ADR 033, 109)
- **FR-12.6** Staff MUST be able to switch the accepted character of a player. A stale switch request MUST be rejected. (ADR 033)
- **FR-12.7** Staff MUST be able to accept choices of an active raid after signups close. Cancelled, completed, and archived raids MUST reject acceptance. (ADR 033)
- **FR-12.8** The accepted state MUST come from the roster. A removed roster row MUST show its signup as pending again. (ADR 033, 076)
- **FR-12.9** A player MUST be able to set the own absence to DECLINED or TENTATIVE, with an optional note of at most 200 characters, until the scheduled start. After the start, the answer MUST be HTTP 409 `raid_started`. (ADR 069, 082)
- **FR-12.10** Staff MUST be able to set or clear an absence for any player while the raid is active. For a pending player the signup list MUST offer the staff decline action directly beside roster acceptance. (ADR 069, 082; Owner 2026-11-19)
- **FR-12.11** An absence MUST NOT change the roster, signups, or bench. (ADR 069)
- **FR-12.12** A TENTATIVE absence MUST NOT change the EP rule. (ADR 082)
- **FR-12.13** For members, a planned or open raid page MUST open on "Anmeldungen". For staff, it MUST open on "Aufstellung". (ADR 081)
- **FR-12.14** The "Anmeldungen" tab MUST list one row per player who signed up, stands in the roster, or has an absence, ordered pending, in the roster, tentative, declined, then by name, with counts per state. Each character MUST show class emblem, class, and spec; roster rows without a signup MUST appear as added by staff. For staff the list MUST come first and their own signup MUST be folded below it. (ADR 097)

### 13. Raid roster

- **FR-13.1** Staff MUST be able to add an existing character to the roster of a raid. (ADR 037)
- **FR-13.2** Each roster row MUST store the character name, class, role (TANK, HEAL, DD), and actual spec of that raid. Later changes of the live character MUST NOT change this snapshot. (ADR 022)
- **FR-13.3** When an existing character is selected, the class MUST come from the character and MUST be read-only. Spec, role, and the "Ersatzbank" flag MUST be editable. (ADR 038)
- **FR-13.4** Bench (Ersatzbank) rows MUST follow the same EP rule as other rows. (ADR 016)
- **FR-13.5** Staff MUST be able to create a new character, and optionally a new player without login, from the raid in one step. The new player MUST get the GUEST role. A player name that exists MUST give a conflict. (ADR 037)
- **FR-13.6** Quick-add MUST need a request key. A repeated identical request MUST return the first result. The same key with other content MUST give a conflict. (ADR 037)
- **FR-13.7** Staff MUST be able to remove a roster row from a PLANNED or OPEN, unarchived raid. The row MUST be deleted and its full content MUST be kept in the audit log. (ADR 076)
- **FR-13.8** Removal MUST be rejected with HTTP 409 `attendance_has_loot` while the character holds loot in that raid that is not withdrawn. (ADR 076)
- **FR-13.9** The roster MUST group rows into Tanks, Heilung, Nahkampf, Fernkampf, and "Schaden · unklar" by stored role, class, and spec. (ADR 036)
- **FR-13.10** Roster filters MUST NOT change roster data. (ADR 068)
- **FR-13.11** Staff MUST be able to correct and add roster rows and loot of PLANNED, OPEN, and COMPLETED raids, also when archived. Cancelled raids, and archived raids that are not COMPLETED, MUST reject these writes. (ADR 018, 032)
- **FR-13.12** A correction of an archived raid MUST NOT change the archive times, run the finalization again, create a successor, or revive a used or expired lock. (ADR 032)
- **FR-13.13** Roster rows from before snapshots existed MUST show missing name, class, role, or spec as unavailable. The system MUST NOT fill them from live character data. (ADR 022)
- **FR-13.14** Staff MUST be able to write an optional note of at most 200 characters on any roster row, for example on a bench row which character the player can also bring. The note MUST be shown with the row, follows the raid-state and reason rules of FR-13.11 and FR-26.5, and is audited. A longer note MUST be rejected; a note stored before this rule stays until it is changed. (Owner 2026-11-08)
- **FR-13.15** On an unarchived PLANNED or OPEN raid, staff with the action "Aufstellung ergänzen" (FR-1.15) for that raid MUST be able to search for a replacement for one non-bench roster seat. The server MUST enforce this permission on every search, request, list, decision, and manual-assignment route. An ADMIN MUST also satisfy the configured second-factor requirement (SC-040). For a declined player in a non-bench seat, the roster MUST offer this staff "Ersatz finden", which opens the search for that seat and runs it; staff without the action keep "Auf die Bank setzen" when they may correct the roster. (Owner 2026-12-31)
- **FR-13.16** Candidate search MUST use the raid's Ersatzbank rows and its open signups, and the active character directory only when staff enter a name. It MUST exclude declined players, the player being replaced for the selected seat and players already in another non-bench roster seat. A candidate without an active website login MAY be shown as manual-only, but MUST NOT receive an online request. A guest with an active website login MAY receive and accept an online request; guests MUST NOT receive push notifications (FR-32.2).
- **FR-13.17** Candidates MUST fill the role of the seat. For a damage seat, candidates of the same damage group (Nahkampf or Fernkampf, FR-13.9) MUST come first; the other group MUST stay available below them with a visible hint. Then candidates MUST be ordered by fit (same class and spec, same class, same role), by raid effects that the roster lacks, by fewer appearances in the ten latest comparable completed raids, and by the longer pause. Raid effects are what a class and spec can bring; the system MUST NOT claim to know talents, auras, pets, totems, or uptime. (ADR 128, 131; Owner 2026-12-31)
- **FR-13.18** Candidate search MUST be read-only and MUST NOT reserve or change a roster seat. Staff MUST be able to refine the search by class, spec, and an optional minimum GearScore. A minimum GearScore MUST exclude candidates below it and candidates without a GearScore. A manual-only character MUST be assignable only after any live candidate response window has ended.
- **FR-13.19** Staff MUST be able to invite one candidate with a login for a seat. The seat selection MUST show when the current player has not declined the raid. Creating an invitation MUST NOT change attendance. At most one PENDING or LEAD_DECISION request may exist for a seat. The invited candidate MUST be able to accept or decline through the authenticated website inbox within 15 minutes. After the request transaction commits, a push MUST be sent to that candidate only when they are an active player with an active login and at least MEMBER role (FR-32.2); a push failure MUST NOT fail the request. Expiry MUST move the request to LEAD_DECISION without changing the roster. (ADR 129)
- **FR-13.20** After expiry, staff MUST be able to choose the next candidate or cancel the request. A manual assignment MUST be rejected while a candidate response window is live. Being a raid leader alone MUST NOT grant these actions (FR-10.17).
- **FR-13.21** On acceptance or a permitted manual assignment, the server MUST revalidate the candidate and perform attendance transfer, removal of stale bench rows, quick-add receipt repointing and audit writes in one transaction. A bench row MUST NOT be removed when its character/player has unwithdrawn loot; the operation MUST be rejected with HTTP 409. The outgoing player's signup MUST remain open, matching normal roster removal (FR-12.8); the outgoing player MUST be excluded only from candidate results for that selected seat. Repeating the same response MUST be idempotent: the server returns the stored request and writes nothing. A different answer to a closed request MUST be rejected with HTTP 409. (ADR 129)
- **FR-13.22** A player MUST have at most one character in the roster of a raid, bench rows included. Adding a second character, or moving a row to a player who already has one, MUST be rejected with HTTP 409 `player_already_in_roster`, naming the character that holds the slot. The rule covers manual rows, signup acceptance, quick-add, and the addon import. Switching the character inside the existing slot and the replacement transfer of FR-13.21 stay possible. Rows that broke this rule before it existed stay and MUST stay correctable. (Owner 2026-10-20, 2027-01-01; ADR 134)
- **FR-13.23** The raid roster, bench included, MUST show each active player's current EP balance in the raid's EP pool next to the player name. A raid without a pool MUST show no balance. The value is the current one, also in archived raids, and MUST NOT be stored with the roster row. When balances cannot be loaded, the roster MUST stay usable without them. (Owner 2027-01-01)

### 14. Loot awards

- **FR-14.1** Staff MUST record a loot award with boss, item, recipient character, and method MAIN, SECOND, ENHANCED, or BOE. (ADR 024)
- **FR-14.2** The boss and item MUST be a pair of the bundled catalog for the instance and size of the raid. Missing raid context MUST give HTTP 409 `catalog_context_required`. An invalid pair MUST give HTTP 400 `catalog_item_invalid`. (ADR 027)
- **FR-14.3** The recipient MUST be a character in the roster of that raid. (ADR 024)
- **FR-14.4** MAIN and ENHANCED MUST count as main-spec loot. SECOND and BOE MUST NOT. (ADR 024)
- **FR-14.5** An ENHANCED award MUST debit X = min(balance, 50) from the recipient's balance in the raid's EP pool, in the same transaction. It MUST require X ≥ 1. Staff MUST NOT choose or split the amount. A raid without a pool MUST reject it with HTTP 409 `raid_has_no_ep_pool`. (ADR 023, 024, 113)
- **FR-14.6** A new ENHANCED award MUST carry a nonblank `request_id`. An identical retry MUST return the stored award. The same key with other content MUST give a conflict. (ADR 024)
- **FR-14.7** When an active item lock matches the item, the award MUST go to the lock owner as MAIN for 0 EP, and the lock MUST become USED. (ADR 012, 017)
- **FR-14.8** A correction that keeps an ENHANCED recipient and method MUST keep the original cost. A change away from ENHANCED MUST refund the cost. A change of the ENHANCED recipient MUST refund the old winner and charge min(new balance, 50). (ADR 024)
- **FR-14.9** Staff MUST be able to withdraw a manual loot award. A reason MUST be required only for an archived raid (FR-26.5). The award MUST stay stored as withdrawn. (ADR 032; Owner 2026-10-22, OQ-1)
  The raid loot list MUST show and count only awards that have not been withdrawn. (Owner 2026-11-25)
  Staff MUST be able to take back a withdrawal under the raid-state and reason rules of FR-13.11 and FR-26.5; the award returns unchanged, its recipient MUST still stand in the roster, a completed raid books only the change in EP eligibility (FR-16.5), and the action MUST be confirmed and audited. Staff see the withdrawn awards of a raid for this. (Owner 2026-12-02, ADR 126)
- **FR-14.13** A correction that changes only the recipient MUST keep the stored boss and item, also for historical loot, and MUST NOT require a new catalog choice (FR-14.2 applies when boss or item change). (Owner 2026-12-02, ADR 126)
- **FR-14.10** Cancelled raids MUST reject loot writes. (ADR 032)
- **FR-14.11** The UI MUST mark an item that was already awarded in the raid. It MUST allow a second award of the same item. (ADR 069)
- **FR-14.12** Loot lists MUST show the recipient character's name. An award without a stored name MUST show the current name of its linked character; a stored name stays as it is. (Owner 2026-10-30)

### 15. Unclaimed loot

- **FR-15.1** Staff MUST be able to record an item that went to nobody, with outcome DISENCHANTED, BANK, or NOBODY, and notes. DISENCHANTED MUST name the roster character who disenchanted the item, stored as its holder; BANK and NOBODY take an optional holder name. The boss and item MUST be a pair of the bundled catalog for the instance and size of the raid, with the errors of FR-14.2. Entries that exist already and addon imports (FR-20.10) keep their own rules. (ADR 089, 107)
- **FR-15.2** Unclaimed loot MUST NOT affect EP, loot counts, tokens, or item locks. (ADR 089)
- **FR-15.3** Staff MUST be able to remove an entry. Removal MUST archive the entry. (ADR 089)
- **FR-15.4** Cancelled raids MUST reject unclaimed loot. Archived raids MUST require a reason for add and remove. (ADR 089)

### 16. Enhance Points

- **FR-16.1** The EP balance MUST be the sum of the EP transactions of the player in one EP pool (FR-16.10); every transaction belongs to exactly one pool. The system MUST NOT change or delete an EP transaction. A correction MUST add a new transaction. (ADR 004)
- **FR-16.2** Archiving MUST award the raid's EP award (FR-16.11) one time, in the raid's pool, to each roster player who got no main-spec loot in the raid, except players excluded under FR-10.12. A raid without a pool or with award 0 MUST award nothing. (ADR 004, 016, 021, 113)
- **FR-16.3** The website MUST NOT generate rolls or offer a spend action, amount selector, or roll button. (ADR 023)
- **FR-16.4** The UI MUST show the balance, the shifted roll range 1+X to 100+X with X = min(balance, 50), and the history. (ADR 023, 026)
- **FR-16.5** A correction of a completed raid MUST add only the change in EP eligibility: the raid's award when a player becomes eligible, minus that award when a player is no longer eligible, in the raid's pool, limited by FR-16.6. (ADR 018, 113)
- **FR-16.6** A correction MUST NOT make an EP balance lower than 0. It MUST take only the points that the player still has. The points not taken MUST NOT be taken later. (Owner 2026-10-22, review)
- **FR-16.7** The system MUST NOT recalculate existing ledger history under new rules. (owner brief)
- **FR-16.8** Before staff save a correction that FR-16.6 limits, the system MUST warn them with the player and the number of points not taken. The audit entry MUST record that number. (Owner 2026-10-22, review)
- **FR-16.9** The public page `/punkte` MUST list every active player with the current EP balance in one pool, without the roll range, sorted by balance descending, then by name. The viewer MUST be able to choose the pool; the first pool (lowest ID) is the default, and with one pool no choice is shown. The public list MUST contain only player ID, player name, and balance, and the public pool list only pool ID and name; EP transactions MUST stay readable only with a session. The page MUST offer a search by name that ignores case and accents and keeps each player's place in the whole list: a signed-in viewer finds a player by player name or by an active character's name and sees which character matched; a visitor without a session searches player names only, because characters need a session (FR-1.5). (Owner 2026-11-03, 2027-01-01; ADR 110, 113)
- **FR-16.10** An ADMIN MUST be able to create and rename EP pools, each with a unique, nonblank name. A pool MUST NOT be deleted. Both writes MUST be audited. Pools exist from migration 089 on with one pool "ICC" that holds all earlier transactions and locks. (Owner 2026-11-08, ADR 113)
- **FR-16.11** A raid series MUST have an optional EP pool and an EP award from 0 to 100 (default 10); several series MAY share a pool (ADR 113, 125). A raid MUST copy pool and award from its series when it is created from the series or when its series is set (FR-10.5), unless staff choose them on the new-raid form (FR-10.1). Changing a series' pool or award MUST give every PLANNED or OPEN, unarchived raid of the series the new values in the same transaction, except a raid that already has EP transactions or item locks; such a raid keeps its values, and the answer MUST name it. Completed and archived raids MUST NOT change. Setting another series on a raid that already has EP transactions or item locks MUST be rejected with HTTP 409 `raid_ep_locked` when it would change the raid's pool or award. (Owner 2026-11-08, ADR 113)
- **FR-16.12** The player profile MUST show balance, roll range, and history for one pool at a time, chosen like FR-16.9. The 50 cap of FR-14.5 and the 150 threshold of FR-17.2 MUST be the same in every pool. (Owner 2026-11-08, ADR 113)

### 17. Item locks

- **FR-17.1** A MEMBER or higher MUST be able to create and cancel only own item locks. No role MAY act on the locks of another player. (ADR 017, 020)
- **FR-17.2** Creating a lock MUST require a balance of at least 150 EP in the raid's EP pool, and the lock MUST belong to that pool. A raid without a pool MUST reject it with HTTP 409 `raid_has_no_ep_pool`. A lock MUST cost 0 EP. (ADR 012, 113)
- **FR-17.3** A player MAY hold locks on different items. A raid MUST have at most one active lock for the same item. A competing lock MUST be rejected. (ADR 012, 017)
- **FR-17.4** Item identity MUST use the trimmed item ID when both records have one, else the trimmed item name. (ADR 017)
- **FR-17.5** Completed, cancelled, and archived raids MUST reject new locks. (ADR 017)
- **FR-17.6** Archiving or cancelling a raid MUST expire each unused lock of the raid without EP loss. (ADR 012, 021; Owner 2026-10-22, OQ-2)
- **FR-17.7** Locks of raids cancelled before 2026-10-22 MUST NOT be changed. (Owner 2026-10-22, OQ-2)

### 18. Armor tokens

- **FR-18.1** Token information MUST come from loot awards of the items "Weiheabzeichen des Beschützers", "Weiheabzeichen des Bezwingers", and "Weiheabzeichen des Eroberers". The system MUST NOT store a token balance. (ADR 041)
- **FR-18.2** The player profile MUST show tokens as a filter of the loot of the player. (ADR 030, 041)

### 19. Wishlist

- **FR-19.1** The owner of a character, MEMBER or higher, MUST be able to add, edit, and remove wishlist items of that character. No other player MAY change them. (ADR 070)
- **FR-19.2** A wishlist item MUST have a priority, notes, a spec MAIN or SECOND (default MAIN), and an "enhanced" flag that only MAIN allows. (ADR 070)
- **FR-19.3** The owner and staff MUST be able to read a wishlist. An unknown character MUST give HTTP 404. (ADR 069)
- **FR-19.4** Staff MUST be able to read the wishlist interests of all roster characters of a raid. (code; Owner 2026-10-22, review)
- **FR-19.5** "Meine Wunschliste" MUST show the characters of a MEMBER, with the main character first. (ADR 081)

### 20. Addon exchange

- **FR-20.1** An authenticated user MUST be able to get the invite export `RS2;INV` of a raid roster with current character names. Bench rows MUST be included only on request. (ADR 045, 070)
- **FR-20.2** The invite header MUST be `RS2;INV;<raidID>;<raidName>;<size>;<YYYY-MM-DD>;<HH:MM>` with date and start time in the series timezone when the raid has a series and a scheduled start, else the five-field `RS2;INV;<raidID>;<raidName>;<size>`. Each line MUST be `<name>;<TANK|HEAL|DD>;<class>;<bench 0/1>`; on request the lines of FR-20.16 follow the roster. (ADR 070, 085, 134)
- **FR-20.3** Roster and loot imports MUST be a preview followed by an explicit apply, by staff, for PLANNED or OPEN raids that are not archived. The loot import MUST also accept a COMPLETED raid, also when archived, under the raid-state rules of FR-13.11 and the reason rule of FR-26.5: the reason is stored on every award, kill, unclaimed entry, and EP correction of the import, and each award books only the change in EP eligibility (FR-16.5), limited by FR-16.6 with one warning for the whole import (FR-16.8). The preview MUST NOT write. (ADR 045, ADR 133; Owner 2026-12-16)
- **FR-20.4** The imports MUST read RS1 (`|`-separated) and RS2 (`;`-separated). (ADR 070)
- **FR-20.5** Roster apply MUST add only selected known characters through the normal roster path. It MUST NOT create unknown characters. The preview MUST hand unknown names to quick-add. (ADR 045)
- **FR-20.6** Loot apply MUST write each line through the normal loot path. Staff MUST choose the method and MAY change the recipient to any roster character. (ADR 045)
- **FR-20.7** Each imported loot line MUST use a raid-scoped request ID from raid, recorder, recording start, and entry ID. A repeated import MUST create nothing new. (ADR 045)
- **FR-20.8** The default method MUST be ENHANCED for an enhanced range, else the spec the addon recorded: MAIN for main spec, SECOND for second spec, also for armor tokens. A focus roll (`fr`, 101-200) MUST be MAIN and cost no EP; a free BoE roll (`boe`) MUST be BOE. Without a recorded spec it MUST be SECOND for armor tokens and MAIN for other items. (ADR 070, 135, 136; Owner 2027-01-01)
- **FR-20.9** `parked` and `deleted` lines MUST be shown and MUST NOT be imported (`not_importable`). (ADR 070)
- **FR-20.10** `disenchanted` and `bank` lines MUST be imported as unclaimed loot, once per line key. (ADR 089)
- **FR-20.11** An import MUST NOT withdraw or move an existing award. The preview MUST warn when the export names another recipient. (ADR 045, 070)
- **FR-20.12** When the addon range and the account balance in the raid's pool disagree, the preview MUST warn and the system MUST debit the account value. (ADR 070)
- **FR-20.13** The owner and staff MUST be able to get the WL2 wishlist export with the current EP balance in a chosen pool (default as FR-16.9), in priority order: header `WL2;<character>;<exportUnix>;<EP balance>`, lines `<itemID>;<ms|os>;<enhanced 0/1>;<rank>;<note>`. (ADR 070)
- **FR-20.14** In the loot import preview, a `held` line with a winner MUST suggest the winner as recipient and be preselected with a warning that the trade is open; a `held` line without a winner MUST NOT be preselected. (ADR 045, 070)
- **FR-20.15** A changed exchange format MUST get a new version prefix and matching changes in the addon repository. (ADR 045)
- **FR-20.16** On request, and not by default, the invite export MUST list after the roster lines the players without a roster row who answered on the website, with a fifth field `SIGNUP`, `TENTATIVE`, or `DECLINED`. An absence wins over a pending signup. It MUST name one character per player (the signed-up one, main first, else the main, else the oldest active character) and MUST NOT contain the note of an absence (FR-12.15). Addon versions that do not know the fifth field skip these lines. (Owner 2026-10-20; ADR 134)
- **FR-20.17** The website side of the calendar sync MUST work with an addon that adds it, and MUST NOT change the bundled addons itself: addon code changes only in the addon repository and arrives through `cmd/sync-addons`. Until the bundled RaidLedger supports the sync, the UI MUST say that it needs such a version. (Owner 2027-01-01; ADR 134)
- **FR-20.18** Staff MUST be able to import the calendar answers that an addon exports as `RS2;CAL;<raidID>;<recorder>;<exportUnix>` with lines `<name>;<answer>`, as preview and apply under FR-20.3. An acceptance MUST become a pending signup with the main spec and remove the player's absence; it MUST be offered also while signups are closed. A refusal MUST become a DECLINED absence, a tentative answer a TENTATIVE one; a note already stored MUST be kept. Nothing in the import MUST change the roster, bench, or other signups (FR-12.11). Unknown characters MUST be shown and never created. Apply MUST carry out only actions that a fresh preview proposes, and MUST report every other one. Preview needs the action "Addon-Aufstellung prüfen", apply needs "Addon-Aufstellung übernehmen" and setting and removing absences for others (FR-1.15). (Owner 2026-10-20, 2027-01-01; ADR 134)
- **FR-20.19** The loot and roster imports MUST NOT use, compare, or warn about the raid ID in the header of the addon export: the opened raid is the target. An addon without an ID writes 0, so the format does not change (FR-20.15). (ADR 135; Owner 2027-01-01)

### 21. Addon downloads

- **FR-21.1** The system MUST list the bundled addons RaidLedger and RaidWishlist with name, version, file name, size, and download URL. (ADR 085)
- **FR-21.2** A download MUST return a zip with one top-level folder named after the addon. The zip MUST contain the addon's `LICENSE` file when its bundle has one. An unknown name MUST give HTTP 404 `addon_not_found`. (ADR 085, 108)
- **FR-21.3** The system MUST provide German pages `/addons`, `/addons/raidledger`, and `/addons/raidwishlist`. (ADR 085)

### 22. Shadowmourne

- **FR-22.1** The system MUST keep one shared list of entries with character, priority, stage, shard count, and shard target. (ADR 086)
- **FR-22.2** Stages MUST be PREQUEST, SOULS, UNHOLY, BLOOD, FROST, SHARDS, FINAL. Staff MAY set any stage. (ADR 086)
- **FR-22.3** Only Krieger, Paladin, and Todesritter MUST be accepted. A character MUST be active on the list only once. (ADR 086)
- **FR-22.4** The shard target MUST default to 50. The count MUST be nonnegative and MUST NOT exceed the target. (ADR 086)
- **FR-22.5** Staff MUST be able to add an entry at the end or at a position and move an entry. Priorities MUST be renumbered 1..n. (ADR 086)
- **FR-22.6** "Fertig" MUST require the shard target and MUST move the entry to history. "Entfernen" MUST archive the entry. (ADR 086)
- **FR-22.7** For UNHOLY, BLOOD, FROST, and SHARDS in a raid, the system MUST suggest the highest-priority roster character on that stage. (ADR 086, 087)
- **FR-22.8** Staff MAY choose a roster character on that stage, or a roster Krieger, Paladin, or Todesritter not on the active list. Other choices MUST be rejected. (ADR 087)
- **FR-22.9** Cancelled and archived raids MUST reject task choices. A choice MUST count only while the character is in the roster. (ADR 086, 087)
- **FR-22.10** Every authenticated user MUST be able to read the list and the raid plan. (ADR 086)

### 23. Recruitment text

- **FR-23.1** Staff MUST be able to read and save a recruitment template for a planned or open raid: one per series, else one per raid. (ADR 068)
- **FR-23.2** The template text MUST have at most 2000 characters and a 5×5 target setup. (ADR 068)
- **FR-23.3** The text MUST support `{{SETUP}}`, `{{SETUP_KURZ}}`, `{{TANK_SPECS}}`, `{{HEAL_SPECS}}`, `{{MDD_SPECS}}`, and `{{RDD_SPECS}}`, computed from the saved roster. (ADR 080)
- **FR-23.4** The server MUST reject a target-setup slot value that the setup editor does not offer: the class-and-spec values, `Maintank`, `Offtank`, `Leer`, and the four Irgendein placeholders `Irgendein Tank`, `Irgendein Heiler`, `Irgendein MDD`, `Irgendein RDD`. A bare `Irgendein` is rejected. (Owner 2026-10-22, OQ-4; Owner 2026-10-25)

### 24. Polls

- **FR-24.1** Staff MUST be able to create and close polls. (ADR 010)
- **FR-24.2** A poll MUST be TEXT (free answer) or CHOICE (ordered options, single or multiple selection). (ADR 039)
- **FR-24.3** A MEMBER or higher MUST have one vote per poll and MAY change it while the poll is open. (code; Owner 2026-10-22, review)
- **FR-24.4** A vote on a closed poll or after its closing time MUST give HTTP 409 `poll_closed`. (code)
- **FR-24.5** A CHOICE vote MUST reference only configured options. Duplicate or too many selections MUST be rejected. (ADR 039)
- **FR-24.6** A poll write without a session MUST give HTTP 401 `unauthenticated`, like every other protected endpoint. (Owner 2026-10-22, OQ-10; amended by ADR 095)
- **FR-24.7** Staff MUST be able to edit an existing poll: title, description, closing time, status OPEN or CLOSED (so a closed poll can be reopened), and for CHOICE polls the options (rename, add, remove, reorder). Poll type and multiple selection MUST NOT change. Renaming an option MUST keep its votes under the new label. Removing an option that has votes MUST be rejected with HTTP 409 `poll_option_has_votes` and change nothing. An OPEN poll MUST NOT get a closing time in the past. The edit MUST be audited with before and after. (Owner 2026-10-24, ADR 096)

### 25. Loot catalog

- **FR-25.1** The catalog MUST come only from the bundled file. The system MUST NOT offer catalog upload or edit. (ADR 027)
- **FR-25.2** Every authenticated role MUST be able to read the catalog. (ADR 027)
- **FR-25.3** The catalog MUST group drops into NORMAL, HEROIC, and HARDMODE, MUST keep the raw source paths of merged drops as source variants, and MUST mark unproven drops as conditional. Loot masks MUST NOT imply a mode. (ADR 027)
- **FR-25.4** The system MUST NOT rewrite historical free-text or imported loot to match the catalog. (ADR 027)
- **FR-25.5** The catalog MUST cover the boss loot of Ulduar, Trial of the Crusader, Icecrown Citadel, and The Ruby Sanctum, in 10 and 25 players and every difficulty these raids have. Trash and recipe tables are not part of it. (Owner 2026-11-08)

### 26. Audit log

- **FR-26.1** Every website write by a user MUST write one audit entry with actor, entity, action, and before and after snapshots. (ADR 077)
- **FR-26.2** Where the write is transactional, the entry MUST be part of the same transaction. (ADR 077)
- **FR-26.3** Snapshots MUST NOT contain secrets (list: SC-031). (ADR 077)
- **FR-26.4** Login, logout, and MFA verification MUST NOT write audit entries. (ADR 077)
- **FR-26.5** Changes to an archived raid MUST require a nonblank reason. Changes to unarchived raids and live characters MUST NOT require a reason. (ADR 032)
- **FR-26.6** An ADMIN MUST be able to read the audit log, newest first, with German labels and the raw snapshots in a collapsed section. The log MUST be read-only. (ADR 074, 075)

### 27. Statistics

- **FR-27.1** The statistics page MUST show raids by status, class distribution, historical roles, loot distribution, most attendances, and most loot entries. (Owner 2026-10-22, OQ-6)
- **FR-27.2** Visitors without a session MUST be able to see the statistics, including loot totals per player. The public statistics MUST NOT show item lists or EP balances. (Owner 2026-10-22, OQ-6)
- **FR-27.3** The statistics response MUST contain only counts, statuses, classes, roles, and player and character names. It MUST NOT contain item IDs or names, EP values, notes, absence reasons, logins, or roles of accounts. The field list is owned by `ARCHITECTURE.md`.
- **FR-27.4** Every list in the statistics MUST have one defined order: raid statuses in the order of FR-10.3 (each status listed, also with 0); other count lists by count descending, then by name ascending in byte order of the UTF-8 text, then by ID ascending. Entries with count 0 MUST be left out except for raid statuses. Top lists MUST keep at most 10 entries after this ordering, so a tie at place 10 is cut by the tie-breakers.
- **FR-27.5** The statistics MUST include every player with matching data, also inactive ones. An anonymised player MUST appear under the replacement name of FR-30.2 and keep the same player ID.

### 28. Guide, version, and language

- **FR-28.1** The system MUST provide the guide `/anleitung` with chapters for each role and generated screenshots. (ADR 083)
- **FR-28.2** The navigation MUST show the application version. A changelog page MUST list user-facing changes in German. (ADR 056)
- **FR-28.3** All user-facing text MUST be German. (owner brief)
- **FR-28.4** The UI MUST show times in the user's local timezone. (ADR 003)
- **FR-28.5** Users MAY install the website as a PWA where the browser supports it; using it MUST NOT require installation. The site MUST offer the browser's install prompt where one exists and the manual steps on iPhone and iPad, MUST show no hint when nothing can be offered or the site already runs installed, and the hint MAY be hidden for the browser session. Installation MUST NOT store pages or API responses on the device (SC-052). (Owner 2026-10-24, #159, ADR 101)

- **FR-28.6** The guide MUST have a chapter on push notifications (FR-32) for Android, iPhone/iPad and PC, readable without a session. `/anleitung/{chapter}` MUST open the guide at that chapter. The push opt-in in the account tab and the iPhone install hint (FR-28.5) MUST link to it. (Owner 2026-12-31)

### 29. Boss kills

- **FR-29.1** A raid MUST have a list of killed bosses. Each entry MUST name a boss of the raid instance and the difficulty of that kill. (Owner 2026-10-22, OQ-7)
- **FR-29.2** Difficulty MUST be recorded per boss, not per raid. (Owner 2026-10-22, OQ-7)
- **FR-29.3** A new loot award of a boss MUST take its difficulty from the kill entry of that boss. (Owner 2026-10-22, OQ-7)
- **FR-29.4** The dashboard MAY show progress from recorded kills. It MUST NOT show kills that were not recorded. (Owner 2026-10-22, OQ-7)
- **FR-29.5** Staff MUST be able to record and remove a kill. These writes MUST follow the raid-state rules of FR-13.11, the reason rule of FR-26.5, and MUST be audited. (Owner 2026-10-22, OQ-11)
- **FR-29.6** A kill MUST have one difficulty: NORMAL, HEROIC, or HARDMODE. The system MUST offer only the difficulties that the catalog has for that boss and raid size. A raid MUST have at most one kill per boss. (Owner 2026-10-22, OQ-11)
- **FR-29.7** When staff record loot of a boss that has no kill in the raid, an award or an item that went to nobody (FR-15.1), the system MUST ask for the difficulty and MUST create the kill in the same transaction as the loot. An item that went to nobody does not block FR-29.9 or FR-29.14. (Owner 2026-10-22, OQ-11; ADR 107)
- **FR-29.8** The addon loot import MUST ask for the difficulty once per boss without a kill, and MUST create the kill as in FR-29.7. (Owner 2026-10-22, OQ-11)
- **FR-29.9** Removal of a kill MUST be rejected while the raid has loot of that boss that is not withdrawn. (Owner 2026-10-22, OQ-11)
- **FR-29.10** The system MUST NOT create kills for loot recorded before this feature. Such raids MUST show that no kills are recorded. (Owner 2026-10-22, OQ-11)
- **FR-29.11** RaidLedger MUST NOT be changed for kills now. A kill export is out of scope. (Owner 2026-10-22, OQ-11)
- **FR-29.12** If FR-29.7 or FR-29.8 meets a kill of that boss that already exists (recorded meanwhile by someone else), the write MUST use the existing kill when the difficulty is the same, and MUST otherwise be rejected with `409 kill_difficulty_conflict` without storing any loot or kill.
- **FR-29.13** If any part of a loot write that creates a kill fails, neither the loot nor the kill MUST be stored; an addon import MUST be all-or-nothing in the same way.
- **FR-29.14** A wrong difficulty MUST be corrected by changing the kill's difficulty. The change MUST be rejected while loot of that boss in the raid is not withdrawn (as FR-29.9), MUST follow FR-29.5, and MUST be audited with old and new difficulty.

### 30. Privacy

- **FR-30.1** The system MUST provide a German privacy page (Datenschutzerklärung) that is readable without login. It MUST name the owner as the responsible person with a contact address (where the values come from: SC-033). (Owner 2026-10-22, OQ-9 and OQ-12)
- **FR-30.2** An ADMIN MUST be able to anonymise a player. Anonymisation MUST delete the login, password, sessions, MFA data, push subscriptions (FR-32), and Rising-Gods profile data, and MUST replace the player name with the name of the player's main character. With several main characters, the oldest main MUST be used; with none, the oldest character; with no character, "Ehemaliges Mitglied #<player ID>". (Owner 2026-10-22, OQ-9, OQ-12 and OQ-13)
- **FR-30.3** Anonymisation MUST keep raid rosters, loot, EP transactions, and character names in raid history. (Owner 2026-10-22, OQ-9)
- **FR-30.4** Audit entries MUST stay without a time limit. They MUST NOT show the name of an anonymised player. Rationale for the privacy page: a traceable, contestable loot and EP record is a legitimate interest of the guild (GDPR Art. 6(1)(f)); only ADMINs can read the audit log (FR-1.8); on erasure requests audit entries are kept but the name is hidden (FR-30.2). A legal review stays recommended (THREAT_MODEL T-039). (Owner 2026-10-22, OQ-9 and OQ-12)
- **FR-30.5** A person MUST ask for anonymisation through the contact on the privacy page. Only an ADMIN MUST be able to do it. Members MUST NOT get a self-service delete. (Owner 2026-10-22, OQ-12)
- **FR-30.6** Login attempts (failed and successful), expired sessions, and expired MFA challenges MUST be deleted once no rule needs them (SC-038). From a Rising-Gods profile only character name, class, specs, and gear score MUST be stored; the raw response MUST NOT be kept (SC-050). (THREAT_MODEL T-022, T-047; Owner 2026-10-23, OD-017)
- **FR-30.7** On a person's request through the privacy contact, an ADMIN MUST be able to download one machine-readable file with all data stored about that player: account (without secrets), characters, signups, absences, roster rows, loot, EP transactions, item locks, wishlist, votes, replacement requests where the player is target, candidate, creator or decision-maker, and audit entries about them. Members get no self-service export. (Owner 2026-10-23, OQ-15)
- **FR-30.8** "Anonymisation" in FR-30.2 is pseudonymisation in GDPR terms: character names stay in raid history (FR-30.3) and are public in game, so a former member can still be recognised by people who know their characters. The privacy page MUST describe it this way and MUST NOT promise that the data becomes anonymous. (THREAT_MODEL T-048)
- **FR-30.9** The privacy page MUST name the push subscription data (FR-32): the endpoint and keys that a player's browser creates, stored only after opt-in and deleted on opt-out, logout, or when the push service reports it gone; and that the browser vendor's push service (Google, Mozilla, Apple, or Microsoft) delivers the encrypted message and sees when it is sent. (Owner 2026-10-24, ADR 102)

### 31. History and bulk changes

- **FR-31.1** Records that affect history MUST be archived (`archived_at`, `removed_at`, `withdrawn_at`), not deleted. (ADR 007)
- **FR-31.2** The only hard deletes MUST be: the merge source (FR-5.5, FR-6.10), a roster row of a planned or open raid (FR-13.7), a revoked absence (FR-12.9), a removed wishlist item (FR-19.1), the account data that anonymisation deletes (FR-30.2), the MFA data that a password reset removes (FR-5.8), and a push subscription (FR-32.3). Each MUST write an audit entry with the removed data, without secrets (FR-26.3); a push subscription that the push service reports as gone, or that stayed unclaimed for 30 days (FR-32.3), is removed by the system without an audit entry. (ADR 056, 069, 076; Owner 2026-10-22, OQ-9)
- **FR-31.3** A bulk write MUST report what it created, skipped, and rejected, and MUST NOT overwrite existing records. (ADR 008)
- **FR-31.4** The system MUST NOT have a Google Sheets integration. Data imported from the old sheet stays authoritative. A future historical import MUST be a one-time offline operation with a database backup, a dry run, and a report, not a web feature. (ADR 066)

### 32. Push notifications

- **FR-32.1** A MEMBER or higher MAY turn push notifications on for the current device in the own account tab, and MUST be able to turn them off again. The browser's permission prompt MUST appear only after the player's click, never on page load. A signed-in player of any role MUST be able to remove the own subscription. Visitors without a session get HTTP 401, a GUEST who subscribes gets HTTP 403. Subscribe and unsubscribe MUST be audited (FR-26.1). (Owner 2026-10-24, ADR 102)
- **FR-32.2** A push MUST be sent for these events only: a poll is created (FR-24.1) — to all subscribed players; one or more raids are created (FR-10.1, FR-9.6, FR-9.7, FR-10.4, FR-10.8) — to all subscribed players, one message per write; a character of a player gets a new roster row in a planned or open, unarchived raid (FR-12.5, FR-13.1, FR-13.5, FR-20.5) — to that player only; a candidate receives a replacement request or is selected as the next candidate (FR-13.19, FR-13.20) — to that candidate only. The player who made the change MUST NOT get a message about it. Recipients MUST be active players with a login and at least the MEMBER role when the message is sent; guests MUST NOT receive a push. Delivery happens after the triggering transaction commits and a delivery failure MUST NOT fail that write (FR-32.4). (Owner 2026-10-24, ADR 102; amended 2026-12-17)
- **FR-32.3** A subscription MUST be deleted when the player turns notifications off, when the player logs out on that device, when the push service answers 404 or 410, and with the source of an account merge (FR-5.4). A subscription MUST belong to the player on the device that turned it on: it MUST stay when the same player signs in again on that device (for example after the session expired), and it MUST NEVER pass to or be delivered for another player. When another player signs in on that device, the server MUST delete the previous player's subscription as part of that sign-in. Signing out on the device MUST delete the player's subscription there; an own password change MUST delete it on the player's other devices (FR-2.13); an Admin change of password, login name, or role MUST delete it on all devices (FR-2.14). After every sign-in, and before it shows the player as signed in, the web client MUST check its subscription in with the server; when the server does not confirm the subscription for this player, or the check-in fails or takes longer than 5 seconds, the client MUST drop the subscription in the browser (fail closed). Signing in MUST NOT depend on push. A subscription without a device (from before ADR 103) MUST get no messages until its own player's browser claims it, and MUST be deleted after 30 days unclaimed. The account tab MUST show the state the server reports. One browser MUST have at most one subscription; subscribing it for another account MUST move it there. A player MUST have at most 10 subscriptions; a new one replaces the oldest. (Owner 2026-10-24, ADR 102; Owner 2026-10-25, ADR 103)
- **FR-32.4** Push MUST be sent after the triggering write has committed and its answer has been sent, within the same request (no background job). A failed or slow delivery MUST be logged and MUST NOT fail or undo the write. (Owner 2026-10-24, ADR 102)
- **FR-32.5** A notification MUST show only a fixed German text for its kind ("Es gibt eine neue Umfrage.", "Es wurde ein neuer Raid geplant.", "Du stehst in einer Raid-Aufstellung.", "Du wirst als Ersatz angefragt.") and MUST open the matching page when clicked. The replacement notification MUST open the website overview containing the inbox. It MUST NOT contain a poll title, raid name, time, or any player or character name. (Owner 2026-10-24, ADR 102; updated 2026-12-17)
- **FR-32.6** Without a configured VAPID key, push MUST be off: the account tab MUST show no opt-in and a subscription request MUST be rejected with HTTP 409 `push_disabled`. The account tab MUST say that iPhone and iPad deliver push only to the installed web app (iOS 16.4 or newer). (Owner 2026-10-24, ADR 102)

## Non-Functional Requirements

- **NFR-1.1** The system MUST NOT start when the configuration, a migration, the bootstrap admin, the bundled catalog, or the addon bundle is invalid, or, in production, when the web build is missing. (ADR 020, 027, 085; Owner 2026-10-22, AQ-3)
- **NFR-1.2** Production startup rules for credentials and secrets: SC-033. (ADR 020)
- **NFR-1.3** Production network exposure: SC-025. (ADR 070)
- **NFR-2.1** The system MUST take a verified database snapshot before each deployment. (ADR 071, 072)
- **NFR-2.2** The system MUST keep 48 hourly, 32 daily, 13 weekly, and 25 monthly database snapshots. A weekly job MUST verify the newest snapshot. (ADR 070)
- **NFR-2.3** An encrypted copy of the newest verified snapshot MUST leave the server every day for storage that the owner controls: a Hetzner Storage Box in another data centre. The server MUST only add copies there and MUST NOT overwrite or delete one. The maximum data loss is therefore one day. Encryption and key rules: SC-034. (ADR 070, ADR 099; Owner 2026-10-22, OQ-8; Owner 2026-10-24, OQ-14)
- **NFR-2.5** A restore from the off-server copy MUST be tested every month: download, decrypt, check, and start the server on it. (Owner 2026-10-22, OQ-8; ADR 099)
- **NFR-3.1** The system MUST cache Rising-Gods name searches for 12 hours and MAY serve them stale for up to 7 days while it refreshes. The cache MUST hold at most 2000 searches. (ADR 044)
- **NFR-3.2** Parallel identical Rising-Gods lookups MUST share one upstream request. (ADR 044)
- **NFR-3.3** A Rising-Gods list result that reached the upstream cap (300 rows) MUST NOT be treated as complete or reused to answer a more specific query. (ADR 044)
- **NFR-4.1** The server MUST reject an oversized request body (limit: SC-020). (code)
- **NFR-4.2** The server MUST close a connection whose request does not complete within a time limit, and MUST finish running requests before it stops. The limit values are in SC-026. (Owner 2026-10-22, AQ-3)
- **NFR-5.1** The production host MUST check for a new release hourly (source branch: SC-036) and restart for kernel updates at 03:00 Europe/Berlin only when a reboot is required. (ADR 072, 073)

## Open Questions

The owner's question and review passes on 2026-10-22, 2026-10-23, and 2026-10-24 resolved OQ-1 to OQ-15. Their answers are in
the requirements marked "Owner 2026-10-22". NFR-2.4 (delete the pre-migration-066 backup) is
done and was removed. IDs are not reused.

- **OQ-17 (resolved)** For active raid staff, an ADMIN may explicitly allow or deny individual tasks per series, overriding the account default in either direction (FR-1.14, ADR 124; Owner 2026-11-20).
- **OQ-18** Which currently ADMIN-only account and security operations may be delegated, to which roles? Until decided the existing ADMIN/MFA restrictions apply.

### Resolved (2026-10-22)

- **OQ-1** Loot withdrawal needs a reason only for archived raids → FR-14.9.
- **OQ-2** Cancelling a raid expires its locks; earlier cancellations unchanged → FR-10.4, FR-17.6, FR-17.7.
- **OQ-3** New registrations become MEMBER; existing GUEST accounts stay → FR-4.5, FR-4.10.
- **OQ-4** The server validates recruitment slot values → FR-23.4.
- **OQ-5** CSRF token on every change, no header bypass; extended to requests without a session by OD-009 → FR-2.8.
- **OQ-6** Statistics are public, including loot totals, no item lists or EP → FR-1.2, FR-27.
- **OQ-7** Difficulty is tracked per boss through a kill log → FR-29.
- **OQ-8** Daily encrypted off-server copy, monthly restore test → NFR-2.3, NFR-2.5.
- **OQ-9** GDPR applies: privacy page and Admin anonymisation → FR-30.
- **OQ-10** Poll writes without a session answer `unauthenticated` (superseded: first answered `login_required`, see ADR 095) → FR-24.6.
- **OQ-11** Kill log details → FR-29.5–29.11.
- **OQ-12** Privacy details → FR-30.1–30.5.
- **OQ-13** Anonymised name: oldest main, else oldest character → FR-30.2.
- **OQ-15** Access to one's own data: on request, Admin download → FR-30.7 (2026-10-23).
- **OQ-16** A substitute MUST be an active RAIDASSISTENT or RAIDLEADER (FR-1.13; Owner 2026-11-19). A delegation never changes an account role.
- **OQ-14** Off-server backup: Hetzner Storage Box, passphrase on the server and with the owner, add-only uploads → NFR-2.3, ADR 099 (2026-10-24).
- Owner review: EP stops at zero with a warning → FR-16.6, FR-16.8; visitor search limit → FR-7.6; pre-066 backup deleted (former NFR-2.4).

### Raid-News (Owner 2026-10-28; #202)
- **FR-NEWS-1** Visitors and players MUST be able to read published raid news; drafts MUST NOT be exposed to non-staff.
- **FR-NEWS-2** RAIDASSISTENT and higher MUST be able to create, edit, publish and unpublish raid news.
- **FR-NEWS-3** Important news MUST display as a modal for signed-in players until individually acknowledged. Confirmed news MUST remain in the list.
