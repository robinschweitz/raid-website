-- Marks a gear score that the owner set by hand; a profile reload then asks before replacing it (FR-6.17, ADR 132).
ALTER TABLE characters ADD COLUMN gear_score_chosen_at DATETIME;
