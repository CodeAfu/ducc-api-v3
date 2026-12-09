-- +goose Up
ALTER TABLE elements
    ADD COLUMN image_id BIGINT REFERENCES images(id) ON DELETE SET NULL;

-- +goose Down
ALTER TABLE elements
    DROP COLUMN image_id;
