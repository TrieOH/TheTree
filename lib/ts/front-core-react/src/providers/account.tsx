import { subscribePreference } from "@trieoh/front-core/analytics";
import { AlertDialog } from "@base-ui/react/alert-dialog";
import { Switch } from "@base-ui/react/switch";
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
      <h1 className="font-heading text-2xl font-semibold">{label(kind)}</h1>
      {q.data ? (
        <>
          <p>Version {q.data.version}</p>
          <Markdown skipHtml>{q.data.content}</Markdown>
        </>
      ) : q.isPending ? (
        <div role="status" className="space-y-3">
          <span className="sr-only">Loading document…</span>
          <div className="h-6 w-1/3 animate-pulse rounded-md bg-muted" />
          <div className="h-4 w-full animate-pulse rounded-md bg-muted" />
          <div className="h-4 w-3/4 animate-pulse rounded-md bg-muted" />
        </div>
      ) : q.isError ? (
        <div role="alert" className="space-y-3 rounded-xl border bg-card p-6">
          <p>Could not load the document.</p>
          <button
            type="button"
            className="rounded-md border px-4 py-2 text-sm"
            onClick={() => void q.refetch()}
          >
            Try again
          </button>
        </div>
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
  const [confirming, setConfirming] = useState(false);
  const [error, setError] = useState("");
  const [busy, setBusy] = useState(false);
  const enabled = !useSyncExternalStore(
    subscribePreference,
    isAnalyticsOptedOut,
    () => true,
  );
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
    } catch (e) {
      setConfirming(false);
      setError(e instanceof Error ? e.message : "Request failed");
    } finally {
      setBusy(false);
    }
  }
  return (
    <section className="w-full space-y-4 py-4">
      {!token && (
        <label className="flex cursor-pointer items-center justify-between gap-4 rounded-xl border bg-card p-4">
          <span className="text-sm font-semibold">
            Usage analytics
            <span className="mt-1 block text-xs font-normal text-muted-foreground">
              {enabled
                ? "After sign-in, we use your account ID without your email."
                : "Off in this browser."}
            </span>
          </span>
          <Switch.Root
            aria-label="Usage analytics"
            checked={enabled}
            onCheckedChange={(next) => {
              setAnalyticsOptOut(!next);
            }}
            className="flex h-6 w-11 shrink-0 items-center rounded-full bg-muted p-1 ring-1 ring-border data-checked:bg-primary"
          >
            <Switch.Thumb className="size-4 rounded-full bg-background shadow-sm transition-transform data-checked:translate-x-5" />
          </Switch.Root>
        </label>
      )}
      <div className="flex flex-wrap gap-2 text-sm font-medium">
        <button
          type="button"
          className="rounded-md border px-4 py-2 hover:bg-muted"
          disabled={busy}
          onClick={() => void run(false)}
        >
          Download my data
        </button>
        <AlertDialog.Root
          open={confirming}
          onOpenChange={(open) => {
            if (!busy) setConfirming(open);
          }}
        >
          <AlertDialog.Trigger
            className="rounded-md px-4 py-2 text-destructive hover:bg-destructive/10"
            disabled={busy}
          >
            Close account
          </AlertDialog.Trigger>
          <AlertDialog.Portal>
            <AlertDialog.Backdrop className="fixed inset-0 z-50 bg-black/50" />
            <AlertDialog.Popup className="fixed top-1/2 left-1/2 z-50 w-[calc(100%-2rem)] max-w-sm -translate-x-1/2 -translate-y-1/2 space-y-4 rounded-2xl border bg-card p-6 shadow-lg">
              <AlertDialog.Title className="font-heading text-lg font-semibold">
                Close your account?
              </AlertDialog.Title>
              <AlertDialog.Description className="text-sm leading-relaxed text-muted-foreground">
                You will be signed out everywhere. Download your data first if
                you want a copy.
              </AlertDialog.Description>
              <div className="flex flex-wrap justify-end gap-2 text-sm">
                <AlertDialog.Close
                  disabled={busy}
                  className="rounded-md border px-4 py-2"
                >
                  Cancel
                </AlertDialog.Close>
                <button
                  type="button"
                  disabled={busy}
                  onClick={() => void run(true)}
                  className="rounded-md bg-destructive px-4 py-2 text-white"
                >
                  Close account
                </button>
              </div>
            </AlertDialog.Popup>
          </AlertDialog.Portal>
        </AlertDialog.Root>
      </div>
      {error && (
        <p role="alert" className="text-sm text-destructive">
          {error}
        </p>
      )}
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
      <main className="mx-auto mt-16 w-[calc(100%-2rem)] max-w-md space-y-5 rounded-2xl border bg-card p-6 shadow-sm sm:p-8">
        <h1 className="font-heading text-2xl font-semibold">
          {blockMessage(block)}
        </h1>
        {block.error_id === "sign-ups-closed" && (
          <p className="text-muted-foreground">
            You can still sign in with an existing account.
          </p>
        )}
        {block.reason && (
          <p className="rounded-xl bg-muted p-4 text-sm wrap-anywhere">
            {block.reason}
          </p>
        )}
        {block.contact_email && (
          <p>
            For appeals, a data copy or deletion, contact{" "}
            <a
              className="underline underline-offset-4 wrap-anywhere"
              href={"mailto:" + block.contact_email}
            >
              {block.contact_email}
            </a>
          </p>
        )}
        {block.data_access_token && (
          <AccountActions request={request} token={block.data_access_token} />
        )}
        <button
          className="w-full rounded-md bg-primary px-4 py-2 text-primary-foreground"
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
