-- +goose Up
-- The legal documents' other languages (ADR-0035). Portuguese stays in
-- legal_documents: every version has it, and it's the text that prevails.
CREATE TABLE legal_document_translations (
    document_id  UUID NOT NULL REFERENCES legal_documents (id),
    language     TEXT NOT NULL
        CONSTRAINT chk_legal_translations_language CHECK (language IN ('en')),
    summary      TEXT NOT NULL,
    content      TEXT NOT NULL, -- Markdown
    CONSTRAINT chk_legal_translations_text CHECK (length(summary) > 0 AND length(content) > 0),
    content_hash TEXT NOT NULL, -- hex SHA-256 of content
    PRIMARY KEY (document_id, language)
);

-- A translation is published in the transaction of its version, whose
-- published_at is that transaction's time, and never changes after that.
-- +goose StatementBegin
CREATE FUNCTION guard_legal_translation() RETURNS trigger AS $$
BEGIN
    IF TG_OP = 'INSERT' AND EXISTS (
        SELECT 1 FROM legal_documents WHERE id = NEW.document_id AND published_at = NOW()
    ) THEN
        RETURN NEW;
    END IF;
    RAISE EXCEPTION 'legal_document_translations: every language is published with its version, and never changes';
END;
$$ LANGUAGE plpgsql;
-- +goose StatementEnd

CREATE TRIGGER trg_legal_translations_immutable
    BEFORE INSERT OR UPDATE OR DELETE ON legal_document_translations
    FOR EACH ROW EXECUTE FUNCTION guard_legal_translation();

-- Which language was read. content_hash is that text's.
ALTER TABLE legal_acceptances
    ADD COLUMN language TEXT NOT NULL DEFAULT 'pt'
        CONSTRAINT chk_legal_acceptances_language CHECK (language IN ('pt', 'en'));

-- +goose StatementBegin
CREATE OR REPLACE FUNCTION guard_legal_acceptance() RETURNS trigger AS $$
BEGIN
    IF TG_OP = 'DELETE' THEN
        IF OLD.account_deleted_at IS NULL THEN
            RAISE EXCEPTION 'legal_acceptances: the record of an existing account is never deleted';
        END IF;
        RETURN OLD;
    END IF;
    IF (NEW.id, NEW.actor_id, NEW.document_id, NEW.content_hash, NEW.source, NEW.accepted_at, NEW.email_hash, NEW.language)
        IS DISTINCT FROM (OLD.id, OLD.actor_id, OLD.document_id, OLD.content_hash, OLD.source, OLD.accepted_at, OLD.email_hash, OLD.language)
        OR (OLD.disowned_at IS NOT NULL AND NEW.disowned_at IS DISTINCT FROM OLD.disowned_at)
        OR (OLD.account_deleted_at IS NOT NULL AND NEW.account_deleted_at IS DISTINCT FROM OLD.account_deleted_at)
        OR (OLD.last_email_hash IS NOT NULL AND NEW.last_email_hash IS DISTINCT FROM OLD.last_email_hash)
        OR (NEW.ip IS DISTINCT FROM OLD.ip AND (NEW.ip IS NOT NULL OR OLD.account_deleted_at IS NULL))
        OR (NEW.user_agent IS DISTINCT FROM OLD.user_agent AND (NEW.user_agent IS NOT NULL OR OLD.account_deleted_at IS NULL))
    THEN
        RAISE EXCEPTION 'legal_acceptances is append-only';
    END IF;
    RETURN NEW;
END;
$$ LANGUAGE plpgsql;
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
CREATE OR REPLACE FUNCTION guard_legal_acceptance() RETURNS trigger AS $$
BEGIN
    IF TG_OP = 'DELETE' THEN
        IF OLD.account_deleted_at IS NULL THEN
            RAISE EXCEPTION 'legal_acceptances: the record of an existing account is never deleted';
        END IF;
        RETURN OLD;
    END IF;
    IF (NEW.id, NEW.actor_id, NEW.document_id, NEW.content_hash, NEW.source, NEW.accepted_at, NEW.email_hash)
        IS DISTINCT FROM (OLD.id, OLD.actor_id, OLD.document_id, OLD.content_hash, OLD.source, OLD.accepted_at, OLD.email_hash)
        OR (OLD.disowned_at IS NOT NULL AND NEW.disowned_at IS DISTINCT FROM OLD.disowned_at)
        OR (OLD.account_deleted_at IS NOT NULL AND NEW.account_deleted_at IS DISTINCT FROM OLD.account_deleted_at)
        OR (OLD.last_email_hash IS NOT NULL AND NEW.last_email_hash IS DISTINCT FROM OLD.last_email_hash)
        OR (NEW.ip IS DISTINCT FROM OLD.ip AND (NEW.ip IS NOT NULL OR OLD.account_deleted_at IS NULL))
        OR (NEW.user_agent IS DISTINCT FROM OLD.user_agent AND (NEW.user_agent IS NOT NULL OR OLD.account_deleted_at IS NULL))
    THEN
        RAISE EXCEPTION 'legal_acceptances is append-only';
    END IF;
    RETURN NEW;
END;
$$ LANGUAGE plpgsql;
-- +goose StatementEnd

ALTER TABLE legal_acceptances DROP COLUMN IF EXISTS language;

DROP TABLE IF EXISTS legal_document_translations;
DROP FUNCTION IF EXISTS guard_legal_translation();
