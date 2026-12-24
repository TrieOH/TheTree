// Package testops is for tests only: the operations that projects and
// organizations cross, over a test's world. Nothing outside tests imports it.
package testops

import (
	"context"

	"IdentityX/internal/features/legal_documents"
	"IdentityX/internal/features/transfers"
	"IdentityX/internal/testseed"

	"github.com/TrieOH/ts/kit/jobs"
)

// noJobs takes every job and runs none.
type noJobs struct{}

func (noJobs) Enqueue(context.Context, jobs.Job) error { return nil }

// Legal are the legal documents' operations, with nothing Required.
func Legal(w *testseed.World) *legal_documents.Operations {
	return legal_documents.New(legal_documents.Deps{
		DB: w.DB, Authz: w.Authz, Hasher: testseed.Hasher, Audit: w.Audit, Jobs: noJobs{}, Tx: w.Tx,
	})
}

// Transfers move projects and organizations, under legal's rules.
func Transfers(w *testseed.World, legal *legal_documents.Operations) *transfers.Operations {
	return transfers.New(transfers.Deps{DB: w.DB, Legal: legal, Authz: w.Authz, Audit: w.Audit, Tx: w.Tx})
}
