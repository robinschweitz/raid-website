-- Raid staff rights become individual actions (FR-1.15, ADR 125). The four
-- former groups keep their bits (1 roster, 2 absence notes, 4 loot and EP,
-- 8 planning) for the action they still name. Each stored group grows by
-- exactly the actions whose routes it guarded before, so no grant widens or
-- narrows: roster 1 -> 16369, loot and EP 4 -> 16760836, planning 8 -> 2130706440.
CREATE TABLE raid_permission_policies_new (
  player_id INTEGER PRIMARY KEY REFERENCES players(id) ON DELETE CASCADE,
  allowed INTEGER NOT NULL CHECK (allowed BETWEEN 0 AND 2147483647),
  assigned_only BOOLEAN NOT NULL
);
INSERT INTO raid_permission_policies_new (player_id, allowed, assigned_only)
SELECT player_id,
  (CASE WHEN allowed & 1 THEN 16369 ELSE 0 END) | (allowed & 2) |
  (CASE WHEN allowed & 4 THEN 16760836 ELSE 0 END) |
  (CASE WHEN allowed & 8 THEN 2130706440 ELSE 0 END),
  assigned_only
FROM raid_permission_policies;
DROP TABLE raid_permission_policies;
ALTER TABLE raid_permission_policies_new RENAME TO raid_permission_policies;

CREATE TABLE raid_substitutes_new (
  raid_id INTEGER NOT NULL REFERENCES raids(id) ON DELETE CASCADE,
  player_id INTEGER NOT NULL REFERENCES players(id) ON DELETE CASCADE,
  grantor_id INTEGER NOT NULL REFERENCES players(id) ON DELETE CASCADE,
  allowed INTEGER NOT NULL CHECK (allowed BETWEEN 1 AND 2147483647),
  PRIMARY KEY (raid_id, player_id)
);
INSERT INTO raid_substitutes_new (raid_id, player_id, grantor_id, allowed)
SELECT raid_id, player_id, grantor_id,
  (CASE WHEN allowed & 1 THEN 16369 ELSE 0 END) | (allowed & 2) |
  (CASE WHEN allowed & 4 THEN 16760836 ELSE 0 END) |
  (CASE WHEN allowed & 8 THEN 2130706440 ELSE 0 END)
FROM raid_substitutes;
DROP TABLE raid_substitutes;
ALTER TABLE raid_substitutes_new RENAME TO raid_substitutes;

-- Per-series exceptions (FR-1.14, ADR 124), per action.
CREATE TABLE series_permission_rules (
  series_id INTEGER NOT NULL REFERENCES raid_series(id) ON DELETE CASCADE,
  player_id INTEGER NOT NULL REFERENCES players(id) ON DELETE CASCADE,
  allow_mask INTEGER NOT NULL CHECK(allow_mask BETWEEN 0 AND 2147483647),
  deny_mask INTEGER NOT NULL CHECK(deny_mask BETWEEN 0 AND 2147483647),
  CHECK((allow_mask & deny_mask)=0 AND (allow_mask | deny_mask)<>0),
  PRIMARY KEY(series_id,player_id)
);
