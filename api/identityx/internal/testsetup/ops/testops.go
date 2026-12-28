// Package ops is for tests only: the operations that projects and
// organizations cross, over a test's world. Nothing outside tests imports it.
package ops

import (
	"IdentityX/internal/features/legal_documents"
	"IdentityX/internal/features/transfers"
	"IdentityX/internal/rules/members"
	"IdentityX/internal/testsetup"
)

// Legal are the legal documents' operations, with nothing Required.
func Legal(w *testsetup.World) *legal_documents.Operations {
	return legal_documents.New(legal_documents.Deps{
		DB: w.DB, Authz: w.Authz, Hasher: testsetup.Hasher, Audit: w.Audit, Queue: w.Queue,
	})
}

// Members says who may be a member, and of what.
func Members(w *testsetup.World) *members.Rules { return members.New(w.DB, w.Authz) }

// Transfers move projects and organizations, under legal's rules.
func Transfers(w *testsetup.World, legal *legal_documents.Operations) *transfers.Operations {
	return transfers.New(transfers.Deps{DB: w.DB, Legal: legal, Authz: w.Authz, Audit: w.Audit})
}
