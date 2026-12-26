import { useQuery } from "@tanstack/react-query";
import { useLocation } from "@tanstack/react-router";
import {
  clearBlock,
  currentBlock,
  subscribeBlock,
  watchLegalDeadlines,
  type AccountRequest,
} from "@trieoh/front-core/auth/bff/client";
import { useAuth } from "@trieoh/identityx-sdk-ts-react";
import { useEffect, useState, useSyncExternalStore } from "react";
import {
  legalPath,
  readLegalDocument,
  type LegalStatus,
} from "./legal-documents";

const OUTDATED = "Documents changed. Read and accept again.";

/** Turns a refused request into an error the person can read. */
function assertAccepted(result: {
  success: boolean;
  message?: string;
  error_id?: string;
}) {
  if (result.success) return;
  throw new Error(
    result.error_id === "legal-version-outdated" ? OUTDATED : result.message,
  );
}

/** What the signed-in person still has to accept. */
function useLegalStatus(
  request: AccountRequest,
  projectId: string,
  enabled: boolean,
) {
  const { auth } = useAuth();
  const profile = auth.profile();
  const query = useQuery({
    queryKey: ["legal-status", projectId, profile?.id],
    enabled,
    retry: false,
    queryFn: async () => {
      const result = await request({
        target: "identityx",
        path: "/me/legal-documents",
      });
      if (!result.success) throw new Error(result.message);
      return result.data as { blocked: boolean; items: LegalStatus[] };
    },
  });
  const { refetch } = query;
  const items = query.data?.items;
  const tokenDue = profile?.legal_acceptance_due;

  useEffect(() => {
    if (!enabled) return;
    return watchLegalDeadlines(tokenDue, items ?? [], () => void refetch());
  }, [enabled, tokenDue, items, refetch]);

  useEffect(() => {
    const reload = () => void refetch();
    window.addEventListener("identityx:legal-overdue", reload);
    return () => window.removeEventListener("identityx:legal-overdue", reload);
  }, [refetch]);

  const pending = (items ?? []).filter((item) => item.needs_acceptance);
  const deadline =
    pending
      .flatMap((item) => item.deadline ?? [])
      .sort((a, b) => Date.parse(a) - Date.parse(b))[0] ?? tokenDue;

  return { query, pending, deadline, overdue: query.data?.blocked === true };
}

/** Whether IdentityX refused a request because the account has no password. */
function useRefusedPassword() {
  const [refused, setRefused] = useState(false);
  useEffect(() => {
    const refuse = () => setRefused(true);
    window.addEventListener("identityx:password-required", refuse);
    return () =>
      window.removeEventListener("identityx:password-required", refuse);
  }, []);
  return [refused, setRefused] as const;
}

/** What stands between the person and the app, and how to solve it. */
export function useAccountGate({
  request,
  projectId,
  publicPaths,
}: {
  request: AccountRequest;
  projectId: string;
  /** Pages that stay open whatever the state of the account. */
  publicPaths: readonly string[];
}) {
  const { auth, isAuthenticated } = useAuth();
  const pathname = useLocation({ select: (location) => location.pathname });
  const block = useSyncExternalStore(
    subscribeBlock,
    currentBlock,
    () => undefined,
  );
  const legal = useLegalStatus(request, projectId, isAuthenticated && !block);
  const [passwordRefused, setPasswordRefused] = useRefusedPassword();
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  const [attempt, setAttempt] = useState(0);

  const open = publicPaths.includes(pathname);
  const needsPassword =
    passwordRefused || auth.profile()?.has_password === false;

  function currentScreen() {
    if (open) return "app";
    if (block) return "blocked";
    if (!isAuthenticated) return "app";
    if (needsPassword) return "password";
    return legal.overdue ? "overdue" : "app";
  }

  /** The consent for the version the person was shown, in the language they read it. */
  async function consentTo(status: LegalStatus) {
    const document = await readLegalDocument(request, projectId, status.kind);
    if (document?.version !== status.current_version) throw new Error(OUTDATED);
    return {
      document: status.kind,
      version: document.version,
      language: document.language,
      accepted: true,
    };
  }

  /** Runs one change at a time, then renews the session so it takes effect. */
  async function run(change: () => Promise<void>) {
    setBusy(true);
    setError("");
    try {
      await change();
      assertAccepted(await auth.refresh());
    } catch (failure) {
      setError(failure instanceof Error ? failure.message : "Please try again.");
      setAttempt((count) => count + 1);
    } finally {
      await legal.query.refetch();
      setBusy(false);
    }
  }

  const accept = (status: LegalStatus) =>
    run(async () => {
      const { version, language } = await consentTo(status);
      assertAccepted(
        await request({
          target: "identityx",
          method: "POST",
          path: `${legalPath(projectId, status.kind)}/acceptances`,
          body: { version, language },
        }),
      );
    });

  const savePassword = (password: string) =>
    run(async () => {
      const consents = await Promise.all(legal.pending.map(consentTo));
      assertAccepted(await auth.setPassword(password, consents));
      setPasswordRefused(false);
    });

  async function signOut() {
    await auth.logout({ forceLogout: true });
    clearBlock();
    location.replace("/auth");
  }

  return {
    screen: currentScreen(),
    block,
    /** The app is open, but there are documents to accept before a deadline. */
    hasNotice: isAuthenticated && !open && legal.pending.length > 0,
    pending: legal.pending,
    deadline: legal.deadline,
    documentsLoaded: !!legal.query.data,
    documentsFailed: legal.query.isError,
    reloadDocuments: () => void legal.query.refetch(),
    busy,
    error,
    /** Changes after each failure, to start the form over. */
    attempt,
    accept,
    savePassword,
    refreshSession: () => run(async () => {}),
    signOut,
    /** Leaves the blocked screen. Closed sign-ups don't have a session to end. */
    leave: () =>
      block?.error_id === "sign-ups-closed" ? clearBlock() : void signOut(),
  };
}

export type AccountGateState = ReturnType<typeof useAccountGate>;
