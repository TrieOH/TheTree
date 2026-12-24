-- +goose Up
-- A group is what separates one event from another inside a wallet, by the
-- app's own ID. The label is only for people to read.
CREATE TABLE groups (
    wallet_id  UUID NOT NULL REFERENCES wallets(id) ON DELETE CASCADE,
    id         TEXT NOT NULL,
    label      TEXT NOT NULL DEFAULT '',
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    PRIMARY KEY (wallet_id, id),
    CONSTRAINT chk_groups_id CHECK (id <> '' AND length(id) <= 200)
);

-- external_group was only text on a payment. Each one becomes a group.
UPDATE intents SET external_group = NULLIF(left(external_group, 200), '') WHERE external_group IS NOT NULL;
INSERT INTO groups (wallet_id, id, created_at)
SELECT wallet_id, external_group, min(created_at) FROM intents WHERE external_group IS NOT NULL GROUP BY 1, 2;
DROP INDEX idx_intents_external_group;
ALTER TABLE intents RENAME COLUMN external_group TO group_id;
ALTER TABLE intents ADD CONSTRAINT fk_intents_group FOREIGN KEY (wallet_id, group_id) REFERENCES groups (wallet_id, id);
CREATE INDEX idx_intents_group ON intents (wallet_id, group_id);

-- +goose Down
DROP INDEX idx_intents_group;
ALTER TABLE intents DROP CONSTRAINT fk_intents_group;
ALTER TABLE intents RENAME COLUMN group_id TO external_group;
CREATE INDEX idx_intents_external_group ON intents (external_group);
DROP TABLE groups;
