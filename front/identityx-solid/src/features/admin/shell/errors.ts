import { createSchema, Schema } from "@trieoh/front-core-solid/effect-schema";

const errorDataSchema = createSchema(
  Schema.Struct({
    detail: Schema.optional(Schema.String),
    message: Schema.optional(Schema.String),
  }),
);

const errorEnvelopeSchema = createSchema(
  Schema.Struct({
    code: Schema.optional(Schema.Number),
    error_id: Schema.optional(Schema.Unknown),
    status: Schema.optional(Schema.Number),
    detail: Schema.optional(Schema.String),
    message: Schema.optional(Schema.String),
    data: Schema.optional(Schema.Unknown),
  }),
);

const wrappedErrorSchema = createSchema(
  Schema.Struct({
    envelope: Schema.Unknown,
  }),
);

export function unwrapError(error: unknown) {
  const wrapped = wrappedErrorSchema.safeParse(error);
  const target = wrapped.success ? wrapped.data.envelope : error;
  const parsed = errorEnvelopeSchema.safeParse(target);
  return parsed.success ? parsed.data : undefined;
}

// The generated client rejects non-2xx responses with the SDK failure envelope.
export function httpStatus(error: unknown): number | undefined {
  const parsed = unwrapError(error);
  return parsed?.code ?? parsed?.status;
}

export function httpMessage(error: unknown): string | undefined {
  const parsed = unwrapError(error);
  if (!parsed) return undefined;
  if (parsed.error_id === "invitation-no-longer-valid") {
    return "The sender can no longer invite you. Ask an admin to send a new invitation.";
  }
  const data = errorDataSchema.safeParse(parsed.data);
  const detail = data.success
    ? (data.data.detail ?? data.data.message)
    : undefined;
  const text = detail ?? parsed.detail ?? parsed.message;
  return text?.trim() || undefined;
}

export class PanelError extends Error { }

export function actionError(
  error: unknown,
  fallback: string,
  messages: Record<number, string>,
) {
  return httpMessage(error) ?? messages[httpStatus(error) ?? 0] ?? fallback;
}
