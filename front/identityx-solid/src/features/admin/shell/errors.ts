// The generated client rejects non-2xx responses with the SDK failure envelope.
export function httpStatus(error: unknown) {
  if (!error || typeof error !== "object") return;
  const result = "envelope" in error ? error.envelope : error;
  if (!result || typeof result !== "object") return;
  if ("code" in result && typeof result.code === "number") return result.code;
  if ("status" in result && typeof result.status === "number")
    return result.status;
}

export function httpMessage(error: unknown): string | undefined {
  if (!error || typeof error !== "object") return;
  const result = "envelope" in error ? error.envelope : error;
  if (!result || typeof result !== "object") return;
  const data =
    "data" in result && result.data && typeof result.data === "object"
      ? result.data
      : result;
  if ("detail" in data && typeof data.detail === "string" && data.detail.trim())
    return data.detail.trim();
  if (
    "message" in data &&
    typeof data.message === "string" &&
    data.message.trim()
  )
    return data.message.trim();
}

export class PanelError extends Error {}
