DROP INDEX IF EXISTS idx_replacement_requests_raid;
DROP INDEX IF EXISTS idx_replacement_requests_candidate;
DROP INDEX IF EXISTS idx_replacement_requests_active_seat;
DROP TABLE IF EXISTS replacement_requests;
DROP INDEX IF EXISTS idx_players_discord_user_id;
ALTER TABLE players DROP COLUMN discord_link_expires_at;
ALTER TABLE players DROP COLUMN discord_link_code_hash;
ALTER TABLE players DROP COLUMN discord_user_id;