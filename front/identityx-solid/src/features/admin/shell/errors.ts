import { errorTexts, readError, type ErrorTexts } from "@gen/errors";

const texts: ErrorTexts = {
  "invitation-no-longer-valid":
    "The sender can no longer invite you. Ask an admin to send a new invitation.",
};

// The generated client rejects non-2xx responses with the SDK failure envelope.
export function httpStatus(error: unknown): number | undefined {
  return readError(error).status;
}

export function httpMessage(error: unknown): string | undefined {
  const failure = readError(error);
  const mapped = failure.name ? texts[failure.name] : undefined;
  if (mapped) {
    return typeof mapped === "function" ? mapped(failure) : mapped;
  }
  return failure.detail?.trim() || undefined;
}

export const errorText = (error: unknown, general: string) =>
  errorTexts(texts, general)(error);

export class PanelError extends Error {}

export function actionError(
  error: unknown,
  fallback: string,
  messages: Record<number, string>,
) {
  return httpMessage(error) ?? messages[httpStatus(error) ?? 0] ?? fallback;
}
