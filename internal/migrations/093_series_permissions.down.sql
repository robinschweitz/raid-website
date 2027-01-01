DROP TABLE series_permission_rules;

-- A former group is kept only when every one of its actions was granted, so the
-- way back never widens a grant.
CREATE TABLE raid_permission_policies_old (
  player_id INTEGER PRIMARY KEY REFERENCES players(id) ON DELETE CASCADE,
  allowed INTEGER NOT NULL CHECK (allowed BETWEEN 0 AND 15),
  assigned_only BOOLEAN NOT NULL
);
INSERT INTO raid_permission_policies_old (player_id, allowed, assigned_only)
SELECT player_id,
  (CASE WHEN allowed & 16369 = 16369 THEN 1 ELSE 0 END) | (allowed & 2) |
  (CASE WHEN allowed & 16760836 = 16760836 THEN 4 ELSE 0 END) |
  (CASE WHEN allowed & 2130706440 = 2130706440 THEN 8 ELSE 0 END),
  assigned_only
FROM raid_permission_policies;
DROP TABLE raid_permission_policies;
ALTER TABLE raid_permission_policies_old RENAME TO raid_permission_policies;

CREATE TABLE raid_substitutes_old (
  raid_id INTEGER NOT NULL REFERENCES raids(id) ON DELETE CASCADE,
  player_id INTEGER NOT NULL REFERENCES players(id) ON DELETE CASCADE,
  grantor_id INTEGER NOT NULL REFERENCES players(id) ON DELETE CASCADE,
  allowed INTEGER NOT NULL CHECK (allowed BETWEEN 1 AND 15),
  PRIMARY KEY (raid_id, player_id)
);
INSERT INTO raid_substitutes_old (raid_id, player_id, grantor_id, allowed)
SELECT raid_id, player_id, grantor_id, legacy FROM (
  SELECT raid_id, player_id, grantor_id,
    (CASE WHEN allowed & 16369 = 16369 THEN 1 ELSE 0 END) | (allowed & 2) |
    (CASE WHEN allowed & 16760836 = 16760836 THEN 4 ELSE 0 END) |
    (CASE WHEN allowed & 2130706440 = 2130706440 THEN 8 ELSE 0 END) AS legacy
  FROM raid_substitutes
) WHERE legacy <> 0;
DROP TABLE raid_substitutes;
ALTER TABLE raid_substitutes_old RENAME TO raid_substitutes;
