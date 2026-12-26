import {
  deleteProjectLegalDraft,
  exportProjectLegalAcceptances,
  getProjectLegalDocumentVersion,
  publishProjectLegalDocument,
  saveProjectLegalDraft,
  scheduleProjectLegalDraft,
  sendProjectLegalTestEmail,
  unscheduleProjectLegalDraft,
  withdrawProjectLegalDocument,
} from "@trieoh/identityx-api";
import type {
  PublishLegalDocumentRequest,
  SaveLegalDraftRequest,
  ScheduleLegalDraftRequest,
} from "@trieoh/identityx-api/schemas";
import { Data, Effect } from "effect";
import { createSchema, Schema } from "@trieoh/front-core-solid/effect-schema";
import {
  httpMessage,
  httpStatus,
  unwrapError,
} from "@/features/admin/shell/errors";
import type { ProjectLegalKind } from "./query-keys";

export class LegalActionError extends Data.TaggedError("LegalActionError")<{
  readonly message: string;
  readonly status?: number;
  readonly affectedUsersMismatch?: number;
}> {}

const conflictSchema = createSchema(
  Schema.Struct({
    active_users: Schema.optional(Schema.Number),
    affected_users: Schema.optional(Schema.Number),
    type: Schema.optional(Schema.String),
  }),
);

function toLegalError(err: unknown, fallback: string): LegalActionError {
  const status = httpStatus(err);
  const parsed = conflictSchema.safeParse(unwrapError(err)?.data ?? err);
  const payload = parsed.success ? parsed.data : undefined;
  const mismatch =
    status === 409 || payload?.type?.includes("legal-affected-users-mismatch");
  return new LegalActionError({
    message: httpMessage(err) ?? fallback,
    status,
    affectedUsersMismatch: mismatch
      ? (payload?.active_users ?? payload?.affected_users)
      : undefined,
  });
}

export const saveDraftEffect = (
  projectId: string,
  kind: ProjectLegalKind,
  body: SaveLegalDraftRequest,
) =>
  Effect.tryPromise({
    try: () => saveProjectLegalDraft(projectId, kind, body),
    catch: (err) => toLegalError(err, "Failed to save draft."),
  });

export const deleteDraftEffect = (projectId: string, kind: ProjectLegalKind) =>
  Effect.tryPromise({
    try: () => deleteProjectLegalDraft(projectId, kind),
    catch: (err) => toLegalError(err, "Failed to delete draft."),
  });

export const sendTestEmailEffect = (
  projectId: string,
  kind: ProjectLegalKind,
) =>
  Effect.tryPromise({
    try: () => sendProjectLegalTestEmail(projectId, kind),
    catch: (err) => toLegalError(err, "Failed to send test email."),
  });

export const scheduleDraftEffect = (
  projectId: string,
  kind: ProjectLegalKind,
  body: ScheduleLegalDraftRequest,
) =>
  Effect.tryPromise({
    try: () => scheduleProjectLegalDraft(projectId, kind, body),
    catch: (err) => toLegalError(err, "Failed to schedule draft."),
  });

export const unscheduleDraftEffect = (
  projectId: string,
  kind: ProjectLegalKind,
) =>
  Effect.tryPromise({
    try: () => unscheduleProjectLegalDraft(projectId, kind),
    catch: (err) => toLegalError(err, "Failed to cancel schedule."),
  });

export const publishLegalEffect = (
  projectId: string,
  kind: ProjectLegalKind,
  body: PublishLegalDocumentRequest,
) =>
  Effect.tryPromise({
    try: () => publishProjectLegalDocument(projectId, kind, body),
    catch: (err) => toLegalError(err, "Failed to publish document."),
  });

export const withdrawLegalEffect = (
  projectId: string,
  kind: ProjectLegalKind,
  version: string,
) =>
  Effect.tryPromise({
    try: () => withdrawProjectLegalDocument(projectId, kind, version),
    catch: (err) => toLegalError(err, "Failed to withdraw version."),
  });

export const inspectVersionEffect = (
  projectId: string,
  kind: ProjectLegalKind,
  version: string,
) =>
  Effect.tryPromise({
    try: () => getProjectLegalDocumentVersion(projectId, kind, version),
    catch: (err) => toLegalError(err, "Failed to load version."),
  });

export const exportAcceptancesEffect = (
  projectId: string,
  kind: ProjectLegalKind,
) =>
  Effect.tryPromise({
    try: () => exportProjectLegalAcceptances(projectId, kind),
    catch: (err) => toLegalError(err, "Failed to export acceptances."),
  });
