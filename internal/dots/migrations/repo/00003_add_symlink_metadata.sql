-- +goose Up
ALTER TABLE files ADD COLUMN kind TEXT NOT NULL DEFAULT 'file';
ALTER TABLE files ADD COLUMN link_target TEXT NOT NULL DEFAULT '';

-- +goose Down
ALTER TABLE files DROP COLUMN link_target;
ALTER TABLE files DROP COLUMN kind;
