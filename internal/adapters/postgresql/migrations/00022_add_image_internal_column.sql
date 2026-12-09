-- +goose Up
ALTER TABLE images
    ADD COLUMN is_internal BOOLEAN NOT NULL DEFAULT false;

-- +goose Down
ALTER TABLE images
    DROP COLUMN is_internal;
