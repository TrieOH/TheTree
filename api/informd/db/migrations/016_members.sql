-- +goose Up
-- One table for the people of everything that has people. What someone may do
-- somewhere is their best role there or in anything around it.
CREATE TABLE members (
    organization_id UUID REFERENCES organizations(id) ON DELETE CASCADE,
    namespace_id    UUID REFERENCES namespaces(id) ON DELETE CASCADE,
    group_id        UUID REFERENCES groups(id) ON DELETE CASCADE,
    form_id         UUID REFERENCES forms(id) ON DELETE CASCADE,
    CONSTRAINT chk_members_one_place CHECK (num_nonnulls(organization_id, namespace_id, group_id, form_id) = 1),
    user_id         UUID NOT NULL,
    role            VARCHAR(16) NOT NULL,
    CONSTRAINT chk_members_role CHECK (role IN ('member', 'admin', 'owner')),
    added_by        UUID,
    added_at        TIMESTAMPTZ NOT NULL DEFAULT now(),
    CONSTRAINT uniq_members UNIQUE NULLS NOT DISTINCT (user_id, organization_id, namespace_id, group_id, form_id)
);
CREATE INDEX idx_members_organization_id ON members (organization_id) WHERE organization_id IS NOT NULL;
CREATE INDEX idx_members_namespace_id ON members (namespace_id) WHERE namespace_id IS NOT NULL;
CREATE INDEX idx_members_group_id ON members (group_id) WHERE group_id IS NOT NULL;
CREATE INDEX idx_members_form_id ON members (form_id) WHERE form_id IS NOT NULL;

INSERT INTO members (organization_id, user_id, role, added_at)
SELECT organization_id, user_id, role, joined_at FROM organization_members;
-- There is one owner now. Whoever was called one next to them is an admin.
INSERT INTO members (namespace_id, user_id, role, added_by, added_at)
SELECT m.namespace_id, m.user_id, CASE WHEN m.role = 'owner' AND m.user_id IS DISTINCT FROM n.owner_id THEN 'admin' ELSE m.role END, m.added_by, m.added_at
FROM namespace_members m JOIN namespaces n ON n.id = m.namespace_id;
INSERT INTO members (form_id, user_id, role, added_by, added_at)
SELECT m.form_id, m.user_id, CASE WHEN m.role = 'owner' AND m.user_id IS DISTINCT FROM f.owner_id THEN 'admin' ELSE m.role END, m.added_by, m.added_at
FROM form_members m JOIN forms f ON f.id = m.form_id;

DROP TABLE organization_members;
DROP TABLE namespace_members;
DROP TABLE form_members;

-- +goose Down
CREATE TABLE organization_members (
    organization_id UUID NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
    user_id         UUID NOT NULL,
    role            VARCHAR(32) NOT NULL,
    CONSTRAINT chk_valid_organization_member_role CHECK (role IN ('member', 'admin', 'owner')),
    joined_at       TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY (organization_id, user_id)
);
CREATE INDEX idx_organization_members_user_id ON organization_members (user_id);
CREATE TABLE namespace_members (
    user_id      UUID NOT NULL,
    namespace_id UUID NOT NULL REFERENCES namespaces(id) ON DELETE CASCADE,
    role         VARCHAR(32) NOT NULL,
    CONSTRAINT chk_valid_namespace_member_role CHECK (role IN ('member', 'admin', 'owner')),
    added_at     TIMESTAMPTZ NOT NULL DEFAULT now(),
    added_by     UUID NOT NULL,
    PRIMARY KEY (user_id, namespace_id)
);
CREATE INDEX idx_namespace_members_role ON namespace_members (role);
CREATE INDEX idx_namespace_members_namespace_id ON namespace_members (namespace_id);
CREATE TABLE form_members (
    form_id  UUID NOT NULL REFERENCES forms(id) ON DELETE CASCADE,
    user_id  UUID NOT NULL,
    role     VARCHAR(32) NOT NULL,
    CONSTRAINT chk_valid_form_member_role CHECK (role IN ('member', 'admin', 'owner')),
    added_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    added_by UUID NOT NULL,
    PRIMARY KEY (user_id, form_id)
);
CREATE INDEX idx_form_members_role ON form_members (role);
CREATE INDEX idx_form_members_form_id ON form_members (form_id);
INSERT INTO organization_members SELECT organization_id, user_id, role, added_at FROM members WHERE organization_id IS NOT NULL;
INSERT INTO namespace_members SELECT user_id, namespace_id, role, added_at, COALESCE(added_by, user_id) FROM members WHERE namespace_id IS NOT NULL;
INSERT INTO form_members SELECT form_id, user_id, role, added_at, COALESCE(added_by, user_id) FROM members WHERE form_id IS NOT NULL;
DROP TABLE members;
