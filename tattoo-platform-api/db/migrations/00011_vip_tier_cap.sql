-- VIP tiers are capped at four (Phase 1b ruling C21): DESIGN.md has four tier tokens,
-- and the web maps rank to token, 1 bronze, 2 silver, 3 gold, 4 black. 00010 allowed
-- ranks 1 to 6; it is already applied on dev databases, so the CHECK is narrowed here
-- rather than there. No studio can hold a rank above 4: the default tiers are 1 to 4 and
-- no API wrote tiers before this release.

-- +goose Up
ALTER TABLE vip_tiers DROP CONSTRAINT vip_tiers_rank_check;
ALTER TABLE vip_tiers ADD CONSTRAINT vip_tiers_rank_check CHECK (rank BETWEEN 1 AND 4);

-- +goose Down
ALTER TABLE vip_tiers DROP CONSTRAINT vip_tiers_rank_check;
ALTER TABLE vip_tiers ADD CONSTRAINT vip_tiers_rank_check CHECK (rank BETWEEN 1 AND 6);
