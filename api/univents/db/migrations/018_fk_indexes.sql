-- +goose Up
-- Indexes for unindexed foreign-key and hot lookup columns across Univents.
-- Soft-deleted tables use partial indexes (WHERE deleted_at IS NULL) to stay
-- small and match the live-row predicates used by queries.

CREATE INDEX idx_events_owner_id ON events (owner_id) WHERE deleted_at IS NULL;
CREATE INDEX idx_event_members_user_id ON event_members (user_id) WHERE deleted_at IS NULL;

CREATE INDEX idx_ticket_types_edition_id ON ticket_types (edition_id) WHERE deleted_at IS NULL;

CREATE INDEX idx_registrations_edition_id ON registrations (edition_id) WHERE deleted_at IS NULL;
CREATE INDEX idx_registrations_ticket_type_id ON registrations (ticket_type_id) WHERE deleted_at IS NULL;

CREATE INDEX idx_product_variants_product_id ON product_variants (product_id) WHERE deleted_at IS NULL;
CREATE INDEX idx_product_purchases_edition_id ON product_purchases (edition_id) WHERE deleted_at IS NULL;
CREATE INDEX idx_product_purchases_variant_id ON product_purchases (variant_id) WHERE deleted_at IS NULL;
CREATE INDEX idx_product_purchases_registration_id ON product_purchases (registration_id) WHERE registration_id IS NOT NULL AND deleted_at IS NULL;

CREATE INDEX idx_programs_edition_id ON programs (edition_id) WHERE deleted_at IS NULL;
CREATE INDEX idx_program_occurrences_program_id ON program_occurrences (program_id) WHERE deleted_at IS NULL;
CREATE INDEX idx_program_occurrences_edition_id ON program_occurrences (edition_id) WHERE deleted_at IS NULL;
CREATE INDEX idx_program_participations_edition_id ON program_participations (edition_id);
CREATE INDEX idx_program_participations_registration_id ON program_participations (registration_id);

CREATE INDEX idx_signatures_edition_id ON signatures (edition_id) WHERE deleted_at IS NULL;
CREATE INDEX idx_signature_requests_edition_id ON signature_requests (edition_id) WHERE deleted_at IS NULL;
CREATE INDEX idx_signature_requests_signature_id ON signature_requests (signature_id) WHERE deleted_at IS NULL;

CREATE INDEX idx_certification_templates_edition_id ON certification_templates (edition_id) WHERE deleted_at IS NULL;
CREATE INDEX idx_certification_template_programs_program_id ON certification_template_programs (program_id);
CREATE INDEX idx_certifications_edition_id ON certifications (edition_id);
CREATE INDEX idx_certifications_program_id ON certifications (program_id) WHERE program_id IS NOT NULL;
CREATE INDEX idx_cert_emission_errors_edition_id ON cert_emission_errors (edition_id);
CREATE INDEX idx_cert_emission_errors_template_id ON cert_emission_errors (template_id) WHERE template_id IS NOT NULL;
CREATE INDEX idx_cert_emission_errors_program_id ON cert_emission_errors (program_id) WHERE program_id IS NOT NULL;

CREATE INDEX idx_badge_templates_ticket_type_id ON badge_templates (ticket_type_id) WHERE ticket_type_id IS NOT NULL AND deleted_at IS NULL;
CREATE INDEX idx_badge_emissions_registration_id ON badge_emissions (registration_id) WHERE registration_id IS NOT NULL;

CREATE INDEX idx_purchase_items_registration_id ON purchase_items (registration_id) WHERE registration_id IS NOT NULL;
CREATE INDEX idx_purchase_items_product_purchase_id ON purchase_items (product_purchase_id) WHERE product_purchase_id IS NOT NULL;

-- +goose Down
DROP INDEX IF EXISTS idx_purchase_items_product_purchase_id;
DROP INDEX IF EXISTS idx_purchase_items_registration_id;
DROP INDEX IF EXISTS idx_badge_emissions_registration_id;
DROP INDEX IF EXISTS idx_badge_templates_ticket_type_id;
DROP INDEX IF EXISTS idx_cert_emission_errors_program_id;
DROP INDEX IF EXISTS idx_cert_emission_errors_template_id;
DROP INDEX IF EXISTS idx_cert_emission_errors_edition_id;
DROP INDEX IF EXISTS idx_certifications_program_id;
DROP INDEX IF EXISTS idx_certifications_edition_id;
DROP INDEX IF EXISTS idx_certification_template_programs_program_id;
DROP INDEX IF EXISTS idx_certification_templates_edition_id;
DROP INDEX IF EXISTS idx_signature_requests_signature_id;
DROP INDEX IF EXISTS idx_signature_requests_edition_id;
DROP INDEX IF EXISTS idx_signatures_edition_id;
DROP INDEX IF EXISTS idx_program_participations_registration_id;
DROP INDEX IF EXISTS idx_program_participations_edition_id;
DROP INDEX IF EXISTS idx_program_occurrences_edition_id;
DROP INDEX IF EXISTS idx_program_occurrences_program_id;
DROP INDEX IF EXISTS idx_programs_edition_id;
DROP INDEX IF EXISTS idx_product_purchases_registration_id;
DROP INDEX IF EXISTS idx_product_purchases_variant_id;
DROP INDEX IF EXISTS idx_product_purchases_edition_id;
DROP INDEX IF EXISTS idx_product_variants_product_id;
DROP INDEX IF EXISTS idx_registrations_ticket_type_id;
DROP INDEX IF EXISTS idx_registrations_edition_id;
DROP INDEX IF EXISTS idx_ticket_types_edition_id;
DROP INDEX IF EXISTS idx_event_members_user_id;
DROP INDEX IF EXISTS idx_events_owner_id;
