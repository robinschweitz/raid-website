-- Discord identity is optional. Only the linked Discord snowflake and a
-- short-lived one-time-code digest are stored; the raw code is never persisted.
ALTER TABLE players ADD COLUMN discord_user_id TEXT NOT NULL DEFAULT '';
ALTER TABLE players ADD COLUMN discord_link_code_hash TEXT;
ALTER TABLE players ADD COLUMN discord_link_expires_at TIMESTAMP;
CREATE UNIQUE INDEX idx_players_discord_user_id ON players(discord_user_id) WHERE discord_user_id <> '';

-- One row per candidate invitation. The seat itself is unchanged while a
-- request is pending; acceptance transfers the attendance row in one transaction.
CREATE TABLE replacement_requests (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  raid_id INTEGER NOT NULL REFERENCES raids(id) ON DELETE RESTRICT,
-- Keep the attendance ID as a historical snapshot, not a foreign key: a completed
-- or cancelled request must not prevent the raid lead from removing that roster row.
  target_attendance_id INTEGER NOT NULL,
  target_player_id INTEGER NOT NULL REFERENCES players(id) ON DELETE RESTRICT,
  target_character_id INTEGER NOT NULL REFERENCES characters(id) ON DELETE RESTRICT,
  candidate_player_id INTEGER NOT NULL REFERENCES players(id) ON DELETE RESTRICT,
  candidate_character_id INTEGER NOT NULL REFERENCES characters(id) ON DELETE RESTRICT,
  candidate_spec TEXT NOT NULL,
  candidate_role TEXT NOT NULL CHECK (candidate_role IN ('TANK','HEAL','DD')),
  status TEXT NOT NULL CHECK (status IN ('PENDING','ASSIGNED','DECLINED','LEAD_DECISION','CANCELLED','SUPERSEDED')),
  requested_at TIMESTAMP NOT NULL,
  expires_at TIMESTAMP NOT NULL,
  responded_at TIMESTAMP,
  decision_by_player_id INTEGER REFERENCES players(id) ON DELETE SET NULL,
  decision_note TEXT NOT NULL DEFAULT '',
  created_by_player_id INTEGER NOT NULL REFERENCES players(id) ON DELETE RESTRICT,
  created_at TIMESTAMP NOT NULL,
  updated_at TIMESTAMP NOT NULL
);
-- A seat may have at most one pending or escalated request at a time.
CREATE UNIQUE INDEX idx_replacement_requests_active_seat
  ON replacement_requests(target_attendance_id)
  WHERE status IN ('PENDING','LEAD_DECISION');
CREATE INDEX idx_replacement_requests_candidate
  ON replacement_requests(candidate_player_id, status, expires_at);
CREATE INDEX idx_replacement_requests_raid
  ON replacement_requests(raid_id, requested_at DESC);
