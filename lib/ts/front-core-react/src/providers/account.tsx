import {
  useEffect,
  useState,
  useSyncExternalStore,
  type ReactNode,
} from "react";
import { useQuery } from "@tanstack/react-query";
import { useLocation } from "@tanstack/react-router";
import { useAuth } from "@trieoh/identityx-sdk-ts-react";
import {
  accountAction,
  blockMessage,
  clearBlock,
  currentBlock,
  subscribeBlock,
  type AccountRequest,
} from "@trieoh/front-core/auth/bff/client";
import { isAnalyticsOptedOut, setAnalyticsOptOut } from "./posthog";
import Markdown from "react-markdown";

type Kind = "terms" | "privacy_policy";
type Props = { request: AccountRequest; projectId: string };
type Published = {
  version: string;
  content: string;
  languages?: { language: string; content: string }[];
};
type Status = {
  kind: Kind;
  current_version: string;
  needs_acceptance: boolean;
  deadline: string | null;
};
const url = (kind: Kind) => (kind === "terms" ? "/terms" : "/privacy");
const label = (kind: Kind) => (kind === "terms" ? "Terms" : "Privacy policy");
const path = (id: string, kind: Kind) =>
  `/projects/${encodeURIComponent(id)}/legal-documents/${kind}`;
async function read(request: AccountRequest, id: string, kind: Kind) {
  const result = await request({ target: "identityx", path: path(id, kind) });
  if (result.code === 404) return null;
  if (!result.success) throw new Error(result.message);
  const doc = result.data as Published;
  const en = doc.languages?.find((t) => t.language === "en");
  return {
    document: kind,
    label: label(kind),
    version: doc.version,
    language: en ? "en" : "pt",
    url: url(kind),
    content: en?.content ?? doc.content,
  };
}
export function useSignUpDocuments(request: AccountRequest, projectId: string) {
  const q = useQuery({
    queryKey: ["legal", projectId],
    queryFn: () =>
      Promise.all([
        read(request, projectId, "terms"),
        read(request, projectId, "privacy_policy"),
      ]),
    retry: false,
  });
  return {
    documents: q.data?.flatMap((doc) => (doc ? [doc] : [])) ?? [],
    loading: q.isPending,
    error: q.isError,
    refresh: async () => {
      await q.refetch();
    },
  };
}
export function LegalPage({
  request,
  projectId,
  kind,
}: Props & { kind: Kind }) {
  const q = useQuery({
    queryKey: ["legal", projectId, kind],
    queryFn: () => read(request, projectId, kind),
    retry: false,
  });
  return (
    <main className="mx-auto max-w-3xl space-y-4 p-8">
      <h1>{label(kind)}</h1>
      {q.data ? (
        <>
          <p>Version {q.data.version}</p>
          <Markdown skipHtml>{q.data.content}</Markdown>
        </>
      ) : q.isPending ? (
        "Loading…"
      ) : q.isError ? (
        "Document unavailable"
      ) : (
        "No published document."
      )}
    </main>
  );
}
export function AccountActions({
  request,
  token,
}: {
  request: AccountRequest;
  token?: string;
}) {
  const [error, setError] = useState("");
  const [busy, setBusy] = useState(false);
  const [enabled, setEnabled] = useState(() => !isAnalyticsOptedOut());
  async function run(close: boolean) {
    if (close && !confirm("Close your account and sign out everywhere?"))
      return;
    setBusy(true);
    setError("");
    try {
      await accountAction(request, close, token);
      if (close) {
        clearBlock();
        location.replace("/auth");
      }
    } catch (e) {
      setError(e instanceof Error ? e.message : "Request failed");
    } finally {
      setBusy(false);
    }
  }
  return (
    <section className="flex flex-col items-start gap-4 py-4">
      {!token && (
        <label>
          <input
            type="checkbox"
            checked={enabled}
            onChange={(e) => {
              setEnabled(e.target.checked);
              setAnalyticsOptOut(!e.target.checked);
            }}
          />{" "}
          Allow usage analytics
        </label>
      )}
      <button disabled={busy} onClick={() => void run(false)}>
        Download my data
      </button>
      <button disabled={busy} onClick={() => void run(true)}>
        Close account
      </button>
      <p role="alert">{error}</p>
    </section>
  );
}
export function AccountGate({
  request,
  projectId,
  children,
}: Props & { children: ReactNode }) {
  const { auth, isAuthenticated } = useAuth();
  const block = useSyncExternalStore(
    subscribeBlock,
    currentBlock,
    () => undefined,
  );
  const pathname = useLocation({ select: (l) => l.pathname });
  const profile = auth.profile();
  const [required, setRequired] = useState(false);
  const [notice, setNotice] = useState("");
  const [busy, setBusy] = useState(false);
  const [revision, setRevision] = useState(0);
  const status = useQuery({
    queryKey: ["legal-status", projectId, profile?.id],
    enabled: isAuthenticated && !block,
    retry: false,
    queryFn: async () => {
      const result = await request({
        target: "identityx",
        path: "/me/legal-documents",
      });
      if (!result.success) throw new Error(result.message);
      return result.data as { blocked: boolean; items: Status[] };
    },
  });
  const pending = (status.data?.items ?? []).filter(
    (item) => item.needs_acceptance,
  );
  const deadline = [
    profile?.legal_acceptance_due,
    ...pending.map((d) => d.deadline),
  ]
    .filter((v): v is string => !!v)
    .sort((a, b) => Date.parse(a) - Date.parse(b))[0];
  const due = deadline ? Date.parse(deadline) : Infinity;
  const [now, setNow] = useState(Date.now);
  useEffect(() => {
    if (!Number.isFinite(due) || now >= due) return;
    const timer = setTimeout(
      () => setNow(Date.now()),
      Math.min(2147483647, Math.max(0, due - Date.now())),
    );
    return () => clearTimeout(timer);
  }, [now, due]);
  useEffect(() => {
    const reload = () => void status.refetch();
    const requirePassword = () => setRequired(true);
    window.addEventListener("identityx:password-required", requirePassword);
    window.addEventListener("identityx:legal-overdue", reload);
    return () => {
      window.removeEventListener("identityx:legal-overdue", reload);
      window.removeEventListener(
        "identityx:password-required",
        requirePassword,
      );
    };
  }, [status.refetch]);
  async function logout() {
    await auth.logout({ forceLogout: true });
    clearBlock();
    location.replace("/auth");
  }
  if (
    [
      "/terms",
      "/privacy",
      "/auth/verify",
      "/auth/reset",
      "/auth/forgot",
    ].includes(pathname)
  )
    return children;
  if (block)
    return (
      <main className="mx-auto max-w-lg space-y-4 p-8">
        <h1>{blockMessage(block)}</h1>
        <p>{block.reason}</p>
        {block.contact_email && (
          <p>
            For appeals, a data copy or deletion, contact{" "}
            <a href={"mailto:" + block.contact_email}>{block.contact_email}</a>
          </p>
        )}
        {block.data_access_token && (
          <AccountActions request={request} token={block.data_access_token} />
        )}
        <button
          onClick={() =>
            block.error_id === "sign-ups-closed" ? clearBlock() : void logout()
          }
        >
          Back to sign in
        </button>
      </main>
    );
  if (!isAuthenticated) return children;
  const password = required || profile?.has_password === false;
  const blocked = password || status.data?.blocked || now >= due;
  async function submit(docs: Status[], passwordValue?: string) {
    setBusy(true);
    setNotice("");
    try {
      const documents = await Promise.all(
        docs.map(async (d) => {
          const doc = await read(request, projectId, d.kind);
          if (!doc || doc.version !== d.current_version)
            throw new Error("Documents changed. Read and accept again.");
          return {
            document: d.kind,
            version: doc.version,
            language: doc.language,
            accepted: true,
          };
        }),
      );
      const doc = documents[0];
      const result = passwordValue
        ? await auth.setPassword(passwordValue, documents)
        : doc
          ? await request({
              target: "identityx",
              method: "POST",
              path: path(projectId, doc.document) + "/acceptances",
              body: { version: doc.version, language: doc.language },
            })
          : null;
      if (result && !result.success)
        throw new Error(
          result.error_id === "legal-version-outdated"
            ? "Documents changed. Read and accept again."
            : result.message,
        );
      if (passwordValue) setRequired(false);
      const fresh = await auth.refresh();
      if (!fresh.success) throw new Error(fresh.message);
    } catch (e) {
      setNotice(e instanceof Error ? e.message : "Please try again.");
      setRevision((v) => v + 1);
    } finally {
      await status.refetch();
      setBusy(false);
    }
  }
  if (!blocked && !pending.length) return children;
  return (
    <>
      <section
        className={
          blocked ? "mx-auto max-w-lg space-y-4 p-8" : "space-y-3 border-b p-4"
        }
        role="region"
        aria-label="Account requirements"
      >
        <h1>
          {password ? "Set your password" : "Review your legal documents"}
        </h1>
        {deadline && (
          <p>
            Acceptance deadline:{" "}
            <time dateTime={deadline}>
              {new Date(deadline).toLocaleString()}
            </time>
          </p>
        )}
        <form
          key={revision}
          className="flex flex-col gap-3"
          onSubmit={(e) => {
            e.preventDefault();
            if (password)
              void submit(
                pending,
                String(new FormData(e.currentTarget).get("password")),
              );
          }}
        >
          {pending.map((d) => (
            <div key={d.kind + d.current_version}>
              {password && (
                <input
                  aria-label={"Accept " + label(d.kind)}
                  type="checkbox"
                  required
                />
              )}
              <a href={url(d.kind)} target="_blank" rel="noreferrer">
                {label(d.kind)} {d.current_version}
              </a>
              {!password && (
                <button
                  type="button"
                  disabled={busy}
                  onClick={() => void submit([d])}
                >
                  Accept
                </button>
              )}
            </div>
          ))}
          {password && (
            <>
              <input
                type="password"
                name="password"
                required
                minLength={8}
                autoComplete="new-password"
                placeholder="New password"
              />
              <button disabled={busy || !status.data}>Save password</button>
            </>
          )}
        </form>
        {status.isError && (
          <button onClick={() => void status.refetch()}>
            Retry loading documents
          </button>
        )}
        {!password && !pending.length && status.data && (
          <button onClick={() => void submit([])}>Refresh session</button>
        )}
        <p role="alert">{notice}</p>
        {blocked && (
          <>
            <AccountActions request={request} />
            <button onClick={() => void logout()}>Sign out</button>
          </>
        )}
      </section>
      {!blocked && children}
    </>
  );
}
export function EmailAction({ mode }: { mode: "forgot" | "verify" | "reset" }) {
  const { auth } = useAuth();
  const [message, setMessage] = useState("");
  const [busy, setBusy] = useState(false);
  return (
    <form
      className="mx-auto flex max-w-sm flex-col gap-4 p-8"
      onSubmit={async (e) => {
        e.preventDefault();
        const data = new FormData(e.currentTarget);
        const token = new URLSearchParams(location.search).get("token");
        if (mode !== "forgot" && !token) {
          setMessage("Missing token");
          return;
        }
        setBusy(true);
        try {
          const result =
            mode === "forgot"
              ? await auth.sendForgotPassword(String(data.get("email")))
              : mode === "reset"
                ? await auth.resetPassword(token!, String(data.get("password")))
                : await auth.verifyEmail(token!);
          setMessage(
            result.success
              ? mode === "forgot"
                ? "Check your inbox if the account exists."
                : "Success. You can sign in now."
              : result.message,
          );
        } catch {
          setMessage("Request failed. Try again.");
        } finally {
          setBusy(false);
        }
      }}
    >
      {mode === "forgot" && (
        <input type="email" name="email" placeholder="Email" required />
      )}
      {mode === "reset" && (
        <input
          type="password"
          name="password"
          autoComplete="new-password"
          minLength={8}
          placeholder="New password"
          required
        />
      )}
      <button disabled={busy}>
        {mode === "forgot"
          ? "Send reset link"
          : mode === "reset"
            ? "Reset password"
            : "Verify email"}
      </button>
      <p role="status">{message}</p>
      <a href="/auth">Sign in</a>
    </form>
  );
}
