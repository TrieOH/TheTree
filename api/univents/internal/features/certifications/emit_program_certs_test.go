package certifications_test

import (
	"testing"
	"uuid"

	"github.com/ovechkin-dm/mockio/v2/mock"

	"univents/internal/features/certifications/jobs"
	"univents/models"
	"univents/ports"

	"github.com/TrieOH/ts/kit/database"
)

func TestEmitCertsForProgram_EnqueuesGrantJob(t *testing.T) {
	ctrl := mock.NewMockController(t)

	programID := uuid.New()
	editionID := uuid.New()

	programs := mock.Mock[ports.ProgramRepo](ctrl)
	editions := mock.Mock[ports.EditionRepo](ctrl)
	authzEvents := mock.Mock[ports.EventRepo](ctrl)

	mock.When(programs.GetByID(mock.AnyContext(), mock.Any[uuid.UUID]())).
		ThenReturn(&models.Program{ID: programID, EditionID: editionID}, nil)
	mock.When(editions.GetByID(mock.AnyContext(), mock.Any[uuid.UUID]())).
		ThenReturn(&models.Edition{ID: editionID, EventID: uuid.New()}, nil)
	mock.When(authzEvents.GetRole(mock.AnyContext(), mock.Any[uuid.UUID](), mock.Any[uuid.UUID]())).
		ThenReturn(models.EventMemberRoleAdmin, nil)

	enq, inserted := recordJobs(t)
	ops := newOps(programs, editions, authzEvents, enq)

	err := ops.EmitCertsForProgram(ownerCtx(), programID)
	if err != nil {
		t.Fatalf("EmitCertsForProgram: %v", err)
	}

	if len(inserted.Values()) != 1 {
		t.Fatalf("want 1 inserted job, got %d", len(inserted.Values()))
	}
	args, ok := inserted.Values()[0].(jobs.GrantCertsForOccurrenceArgs)
	if !ok {
		t.Fatalf("want GrantCertsForOccurrenceArgs, got %T", inserted.Values()[0])
	}
	if args.EditionID != editionID || args.ProgramID != programID {
		t.Errorf("unexpected job args: %+v", args)
	}
}

func TestEmitCertsForProgram_StaffIsForbidden(t *testing.T) {
	ctrl := mock.NewMockController(t)

	programID := uuid.New()

	programs := mock.Mock[ports.ProgramRepo](ctrl)
	editions := mock.Mock[ports.EditionRepo](ctrl)
	authzEvents := mock.Mock[ports.EventRepo](ctrl)

	mock.When(programs.GetByID(mock.AnyContext(), mock.Any[uuid.UUID]())).
		ThenReturn(&models.Program{ID: programID, EditionID: uuid.New()}, nil)
	mock.When(editions.GetByID(mock.AnyContext(), mock.Any[uuid.UUID]())).
		ThenReturn(&models.Edition{ID: uuid.New(), EventID: uuid.New()}, nil)
	mock.When(authzEvents.GetRole(mock.AnyContext(), mock.Any[uuid.UUID](), mock.Any[uuid.UUID]())).
		ThenReturn(models.EventMemberRoleStaff, nil)

	enq, inserted := recordJobs(t)
	ops := newOps(programs, editions, authzEvents, enq)

	err := ops.EmitCertsForProgram(ownerCtx(), programID)
	if err == nil {
		t.Fatal("want forbidden error, got nil")
	}
	if len(inserted.Values()) != 0 {
		t.Fatal("job must not be enqueued for a non-admin actor")
	}
}

func TestEmitCertsForProgram_UnknownProgram(t *testing.T) {
	ctrl := mock.NewMockController(t)

	programs := mock.Mock[ports.ProgramRepo](ctrl)
	mock.When(programs.GetByID(mock.AnyContext(), mock.Any[uuid.UUID]())).
		ThenReturn(nil, database.ErrNotFound)

	enq, inserted := recordJobs(t)
	ops := newOps(programs, mock.Mock[ports.EditionRepo](ctrl), mock.Mock[ports.EventRepo](ctrl), enq)

	err := ops.EmitCertsForProgram(ownerCtx(), uuid.New())
	if err == nil {
		t.Fatal("want not-found error, got nil")
	}
	if len(inserted.Values()) != 0 {
		t.Fatal("job must not be enqueued for an unknown program")
	}
}
