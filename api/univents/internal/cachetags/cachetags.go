// Package cachetags names what the edge-cached reads hold (ADR-0020): one
// tag per entity, one per collection. A read tags its response with what
// it returns; a write purges the entity it changed and the collections it
// sits in. The cached payloads embed nothing from other entities (no
// stock, no counts), so a write never reaches past its own collections.
package cachetags

import "uuid"

const Events = "events"

// Event is one event, however it is addressed (by id or by slug).
func Event(id uuid.UUID) string { return "event:" + id.String() }

func EventEditions(eventID uuid.UUID) string { return "event:" + eventID.String() + ":editions" }

// Edition is one edition, however it is addressed (by id or by slug).
func Edition(id uuid.UUID) string { return "edition:" + id.String() }

func EditionProducts(editionID uuid.UUID) string { return edition(editionID, "products") }

// Product is one product (and its variant list).
func Product(id uuid.UUID) string { return "product:" + id.String() }

// Variant is one product variant (by id or vendor code).
func Variant(id uuid.UUID) string { return "variant:" + id.String() }

func EditionTicketTypes(editionID uuid.UUID) string { return edition(editionID, "ticket-types") }

func TicketType(id uuid.UUID) string { return "ticket-type:" + id.String() }

func EditionPrograms(editionID uuid.UUID) string { return edition(editionID, "programs") }

func Program(id uuid.UUID) string { return "program:" + id.String() }

func ProgramOccurrences(programID uuid.UUID) string {
	return "program:" + programID.String() + ":occurrences"
}

func EditionOccurrences(editionID uuid.UUID) string { return edition(editionID, "occurrences") }

func Occurrence(id uuid.UUID) string { return "occurrence:" + id.String() }

func EditionBadges(editionID uuid.UUID) string { return edition(editionID, "badges") }

func BadgeTemplate(id uuid.UUID) string { return "badge-template:" + id.String() }

func EditionCertTemplates(editionID uuid.UUID) string { return edition(editionID, "cert-templates") }

func CertTemplate(id uuid.UUID) string { return "cert-template:" + id.String() }

func CertTemplateLinks(templateID uuid.UUID) string {
	return "cert-template:" + templateID.String() + ":links"
}

// Certification is one emitted certification (including its public verification lookup).
func Certification(id uuid.UUID) string { return "certification:" + id.String() }

func edition(id uuid.UUID, collection string) string {
	return "edition:" + id.String() + ":" + collection
}
