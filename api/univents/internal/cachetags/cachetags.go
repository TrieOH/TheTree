// Package cachetags names what the edge-cached reads hold (ADR-0020): one
// tag per entity, one per collection. A read tags its response with what
// it returns; a write purges the entity it changed and the collections it
// sits in. The cached payloads embed nothing from other entities (no
// stock, no counts), so a write never reaches past its own collections.
package cachetags

import "uuid"

// Events is the public event list.
const Events = "events"

// Event is one event, however it is addressed (by id or by slug).
func Event(id uuid.UUID) string { return "event:" + id.String() }

// EventEditions is an event's public edition list.
func EventEditions(eventID uuid.UUID) string { return "event:" + eventID.String() + ":editions" }

// Edition is one edition, however it is addressed (by id or by slug).
func Edition(id uuid.UUID) string { return "edition:" + id.String() }

// EditionProducts is an edition's product list.
func EditionProducts(editionID uuid.UUID) string { return edition(editionID, "products") }

// Product is one product (and its variant list).
func Product(id uuid.UUID) string { return "product:" + id.String() }

// Variant is one product variant (by id or vendor code).
func Variant(id uuid.UUID) string { return "variant:" + id.String() }

// EditionTicketTypes is an edition's ticket type list.
func EditionTicketTypes(editionID uuid.UUID) string { return edition(editionID, "ticket-types") }

// TicketType is one ticket type by ID.
func TicketType(id uuid.UUID) string { return "ticket-type:" + id.String() }

// EditionPrograms is an edition's program list.
func EditionPrograms(editionID uuid.UUID) string { return edition(editionID, "programs") }

// Program is one program by ID.
func Program(id uuid.UUID) string { return "program:" + id.String() }

// ProgramOccurrences is one program's occurrence list.
func ProgramOccurrences(programID uuid.UUID) string {
	return "program:" + programID.String() + ":occurrences"
}

// EditionOccurrences is an edition's occurrence list.
func EditionOccurrences(editionID uuid.UUID) string { return edition(editionID, "occurrences") }

// Occurrence is one program occurrence by ID.
func Occurrence(id uuid.UUID) string { return "occurrence:" + id.String() }

// EditionBadges is an edition's badge template list.
func EditionBadges(editionID uuid.UUID) string { return edition(editionID, "badges") }

// BadgeTemplate is one badge template by ID.
func BadgeTemplate(id uuid.UUID) string { return "badge-template:" + id.String() }

// EditionCertTemplates is an edition's certification template list.
func EditionCertTemplates(editionID uuid.UUID) string { return edition(editionID, "cert-templates") }

// CertTemplate is one certification template by ID.
func CertTemplate(id uuid.UUID) string { return "cert-template:" + id.String() }

// CertTemplateLinks is one certification template's program links list.
func CertTemplateLinks(templateID uuid.UUID) string {
	return "cert-template:" + templateID.String() + ":links"
}

// Certification is one emitted certification (including its public verification lookup).
func Certification(id uuid.UUID) string { return "certification:" + id.String() }

func edition(id uuid.UUID, collection string) string {
	return "edition:" + id.String() + ":" + collection
}
