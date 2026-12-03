-- word_overrides replaces word rules of the quality profile for one movie
-- or series (JSON of release.WordOverrides; empty when nothing is
-- overridden).

-- +goose Up
ALTER TABLE movies ADD COLUMN word_overrides TEXT NOT NULL DEFAULT '';
ALTER TABLE series ADD COLUMN word_overrides TEXT NOT NULL DEFAULT '';

-- +goose Down
ALTER TABLE series DROP COLUMN word_overrides;
ALTER TABLE movies DROP COLUMN word_overrides;
