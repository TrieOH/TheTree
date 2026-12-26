import { subscribePreference } from "@trieoh/front-core/analytics";
import {
  accountAction,
  clearBlock,
  type AccountRequest,
} from "@trieoh/front-core/auth/bff/client";
import { useState, useSyncExternalStore } from "react";
import { isAnalyticsOptedOut, setAnalyticsOptOut } from "../providers/posthog";

/** Whether this browser sends usage analytics, and how to change it. */
export function useUsageAnalytics() {
  const optedOut = useSyncExternalStore(
    subscribePreference,
    isAnalyticsOptedOut,
    // The server can't know the choice, so it renders the private one.
    () => true,
  );
  return {
    enabled: !optedOut,
    setEnabled: (enabled: boolean) => setAnalyticsOptOut(!enabled),
  };
}

/** Data export and account closing. `token` stands in for the session when the account can't have one. */
export function useAccountActions(request: AccountRequest, token?: string) {
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");

  async function run(close: boolean) {
    if (busy) return;
    setBusy(true);
    setError("");
    try {
      await accountAction(request, close, token);
      if (close) {
        clearBlock();
        location.replace("/auth");
      }
    } catch (failure) {
      setError(failure instanceof Error ? failure.message : "Request failed");
    } finally {
      setBusy(false);
    }
  }

  return {
    busy,
    error,
    download: () => run(false),
    close: () => run(true),
  };
}
