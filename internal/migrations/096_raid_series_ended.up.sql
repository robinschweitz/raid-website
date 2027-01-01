-- Marks a series that an Admin ended: it gets no new raids until it is resumed (FR-9.11, ADR 137).
ALTER TABLE raid_series ADD COLUMN ended_at DATETIME;
