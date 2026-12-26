import { useState } from "react";

interface AuthResult {
  success: boolean;
  message?: string;
}

/** Runs one auth request at a time and keeps what to tell the person about it. */
export function useAuthRequest(successMessage: string) {
  const [busy, setBusy] = useState(false);
  const [done, setDone] = useState(false);
  const [message, setMessage] = useState("");

  async function send(request: () => Promise<AuthResult>) {
    setBusy(true);
    try {
      const result = await request();
      setDone(result.success);
      setMessage(result.success ? successMessage : (result.message ?? ""));
    } catch {
      setMessage("Request failed. Try again.");
    } finally {
      setBusy(false);
    }
  }

  return { busy, done, message, send };
}
