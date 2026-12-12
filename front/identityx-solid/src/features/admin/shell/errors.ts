// The generated client rejects non-2xx responses with the SDK failure envelope.
export function httpStatus(error: unknown) {
  if (!error || typeof error !== "object") return;
  const result = "envelope" in error ? error.envelope : error;
  if (!result || typeof result !== "object") return;
  if ("code" in result && typeof result.code === "number") return result.code;
  if ("status" in result && typeof result.status === "number")
    return result.status;
}

export class PanelError extends Error {}
