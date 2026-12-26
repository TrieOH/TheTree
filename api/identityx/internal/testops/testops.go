// Package testops is for tests only: the operations that projects and
// organizations cross, over a test's world. Nothing outside tests imports it.
package testops

import (
	"IdentityX/internal/features/legal_documents"
	"IdentityX/internal/features/transfers"
	"IdentityX/internal/testseed"
)

// Legal are the legal documents' operations, with nothing Required.
func Legal(w *testseed.World) *legal_documents.Operations {
	return legal_documents.New(legal_documents.Deps{
		DB: w.DB, Authz: w.Authz, Hasher: testseed.Hasher, Audit: w.Audit, Jobs: w.Jobs,
	})
}

// Transfers move projects and organizations, under legal's rules.
func Transfers(w *testseed.World, legal *legal_documents.Operations) *transfers.Operations {
	return transfers.New(transfers.Deps{DB: w.DB, Legal: legal, Authz: w.Authz, Audit: w.Audit})
}
