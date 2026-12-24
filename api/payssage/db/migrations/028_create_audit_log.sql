-- +goose Up
-- The audit log. No foreign keys, on purpose: an entry outlives the wallet,
-- the organization and the account it names.
CREATE TABLE audit_log (
    id              UUID PRIMARY KEY, -- UUIDv7, made with occurred_at: ids sort by time
    occurred_at     TIMESTAMPTZ NOT NULL,
    action          TEXT NOT NULL,
    important       BOOLEAN NOT NULL,
    failed          BOOLEAN NOT NULL,
    actor_kind      TEXT NOT NULL,
    actor_id        UUID,
    key_name        TEXT NOT NULL,
    claimed_user    TEXT NOT NULL,
    ip              TEXT NOT NULL,
    target_id       UUID,
    wallet_id       UUID,
    organization_id UUID,
    before          JSONB,
    after           JSONB
);
CREATE INDEX idx_audit_log_wallet ON audit_log (wallet_id, id DESC) WHERE wallet_id IS NOT NULL;
CREATE INDEX idx_audit_log_organization ON audit_log (organization_id, id DESC) WHERE organization_id IS NOT NULL;
CREATE INDEX idx_audit_log_actor ON audit_log (actor_id, id DESC) WHERE actor_id IS NOT NULL;
CREATE INDEX idx_audit_log_expired ON audit_log (important, occurred_at);

-- Nobody changes an entry, and nobody deletes one before its time.
-- +goose StatementBegin
CREATE FUNCTION keep_audit_log() RETURNS trigger AS $$
BEGIN
    IF TG_OP = 'DELETE' AND OLD.occurred_at < now() - (CASE WHEN OLD.important THEN interval '5 years' ELSE interval '6 months' END) THEN
        RETURN OLD;
    END IF;
    RAISE EXCEPTION 'audit_log only grows';
END;
$$ LANGUAGE plpgsql;
-- +goose StatementEnd
CREATE TRIGGER trg_keep_audit_log BEFORE UPDATE OR DELETE ON audit_log
    FOR EACH ROW EXECUTE FUNCTION keep_audit_log();

-- +goose Down
DROP TABLE audit_log;
DROP FUNCTION keep_audit_log();
