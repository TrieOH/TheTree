-- +goose Up
-- Wallets are handed over too, to an organization or to one of its members.
ALTER TABLE transfers
    ALTER COLUMN organization_id DROP NOT NULL,
    ALTER COLUMN to_actor_id DROP NOT NULL,
    ADD COLUMN wallet_id UUID REFERENCES wallets(id) ON DELETE CASCADE,
    ADD COLUMN to_organization_id UUID REFERENCES organizations(id) ON DELETE CASCADE,
    ADD CONSTRAINT chk_transfers_what CHECK (num_nonnulls(organization_id, wallet_id) = 1 AND num_nonnulls(to_actor_id, to_organization_id) = 1);
CREATE UNIQUE INDEX uniq_transfers_pending_wallet ON transfers (wallet_id) WHERE status = 'pending';

-- +goose Down
DELETE FROM transfers WHERE wallet_id IS NOT NULL;
ALTER TABLE transfers
    DROP CONSTRAINT chk_transfers_what,
    DROP COLUMN to_organization_id,
    DROP COLUMN wallet_id,
    ALTER COLUMN to_actor_id SET NOT NULL,
    ALTER COLUMN organization_id SET NOT NULL;
