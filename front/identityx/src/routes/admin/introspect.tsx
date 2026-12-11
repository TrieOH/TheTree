import { keepPreviousData, useQuery } from "@tanstack/react-query";
import { createFileRoute } from "@tanstack/react-router";
import { ModernIntrospect, useAuth } from "@trieoh/identityx-sdk-ts-react";
import {
  AlertCircle,
  Check,
  Copy,
  Eye,
  EyeOff,
  RefreshCw,
  ShieldCheck,
  Terminal,
} from "lucide-react";
import { useCallback, useState } from "react";
import { cn } from "@/shared/lib/utils";

export const Route = createFileRoute("/admin/introspect")({
  component: RouteComponent,
});

function CopyButton({ json }: { json: string }) {
  const [copied, setCopied] = useState(false);

  const handleCopy = useCallback(() => {
    navigator.clipboard.writeText(json).then(() => {
      setCopied(true);
      setTimeout(() => setCopied(false), 2000);
    });
  }, [json]);

  return (
    <button
      type="button"
      onClick={handleCopy}
      className={cn(
        "flex items-center gap-1.5 text-[11px] font-medium px-2.5 py-1.5 rounded-lg border transition-all",
        copied
          ? "border-green-400/50 bg-green-50 dark:bg-green-950/20 text-green-700 dark:text-green-400"
          : "border-border bg-muted/50 text-muted-foreground hover:text-foreground hover:bg-muted",
      )}
    >
      {copied ? (
        <>
          <Check className="w-3 h-3" /> Copied!
        </>
      ) : (
        <>
          <Copy className="w-3 h-3" /> Copy JSON
        </>
      )}
    </button>
  );
}

function maskApiKey(rawKey: string): string {
  const parts = rawKey.split("_");
  if (parts.length >= 4) {
    const header = parts.slice(0, 3).join("_");
    const secret = parts.slice(3).join("_");
    const tail = secret.length > 4 ? secret.slice(-4) : "";
    return `${header}_••••${tail}`;
  }
  if (rawKey.length <= 8) {
    return "••••••••";
  }
  return `${rawKey.slice(0, 4)}••••${rawKey.slice(-4)}`;
}

function RouteComponent() {
  const { auth } = useAuth();
  const [showRaw, setShowRaw] = useState(false);
  const [showApiKey, setShowApiKey] = useState(false);
  const [apiKey, setApiKey] = useState("");
  const [draftApiKey, setDraftApiKey] = useState("");

  const { data, isLoading, isError, error, refetch, isFetching } = useQuery({
    queryKey: ["introspect", apiKey],
    queryFn: () => auth.introspect(apiKey || undefined),
    retry: 1,
    placeholderData: keepPreviousData,
  });

  const introspectResponse = data?.success ? data.data : undefined;
  const introspectError = data && !data.success ? data : undefined;

  return (
    <div className="min-w-75 w-full max-w-5xl mx-auto flex flex-col gap-6 px-4 py-6 sm:px-6 lg:px-10 lg:py-10">
      {/* Header */}
      <div className="flex flex-col gap-3 sm:flex-row sm:items-center sm:justify-between">
        <div className="flex items-center gap-2.5">
          <div className="w-8 h-8 rounded-lg bg-primary/10 flex items-center justify-center shrink-0">
            <ShieldCheck className="w-4 h-4 text-primary" />
          </div>
          <div>
            <h1 className="text-base font-semibold text-foreground leading-tight">
              Introspect
            </h1>
            <p className="text-[12px] text-muted-foreground">
              Inspect your current session token
            </p>
          </div>
        </div>

        {introspectResponse && (
          <div className="flex items-center gap-2 flex-wrap">
            <CopyButton json={JSON.stringify(introspectResponse, null, 2)} />
            <button
              type="button"
              onClick={() => setShowRaw(!showRaw)}
              className={cn(
                "flex items-center gap-1.5 text-[11px] font-medium px-2.5 py-1.5 rounded-lg border transition-all",
                showRaw
                  ? "border-primary/40 bg-primary/5 text-primary"
                  : "border-border bg-muted/50 text-muted-foreground hover:text-foreground hover:bg-muted",
              )}
            >
              <Terminal className="w-3 h-3" /> Raw
            </button>
            <button
              type="button"
              onClick={() => refetch()}
              disabled={isFetching}
              className="flex items-center gap-1.5 text-[11px] font-medium px-2.5 py-1.5 rounded-lg border border-border bg-muted/50 text-muted-foreground hover:text-foreground hover:bg-muted transition-all disabled:opacity-50"
            >
              <RefreshCw
                className={cn("w-3 h-3", isFetching && "animate-spin")}
              />
              Refresh
            </button>
          </div>
        )}
      </div>

      <form
        onSubmit={(event) => {
          event.preventDefault();
          setApiKey(draftApiKey.trim());
        }}
        className="rounded-xl border border-border/60 bg-card shadow-sm p-4 flex flex-col gap-3"
      >
        <div className="flex flex-col gap-1">
          <span className="text-[10px] font-bold uppercase tracking-wider text-muted-foreground">
            Optional API Key
          </span>
          <p className="text-xs text-muted-foreground">
            When provided, introspect authenticates with{" "}
            <code className="font-mono text-[11px] bg-muted px-1 py-0.5 rounded">
              X-API-KEY
            </code>{" "}
            instead of your current session.
          </p>
        </div>
        <div className="flex items-center gap-2">
          <div className="relative flex-1 min-w-0">
            <input
              type={showApiKey ? "text" : "password"}
              autoComplete="off"
              spellCheck={false}
              value={draftApiKey}
              onChange={(event) => setDraftApiKey(event.target.value)}
              placeholder="Paste an API key…"
              className="w-full rounded-lg border border-border bg-background pl-3 pr-9 py-2 text-sm text-foreground font-mono outline-none transition-colors placeholder:font-sans placeholder:text-muted-foreground focus:border-primary/50"
            />
            <button
              type="button"
              onClick={() => setShowApiKey((prev) => !prev)}
              aria-label={showApiKey ? "Hide API key" : "Show API key"}
              className="absolute right-2.5 top-1/2 -translate-y-1/2 text-muted-foreground hover:text-foreground transition-colors cursor-pointer"
            >
              {showApiKey ? (
                <EyeOff className="w-4 h-4" />
              ) : (
                <Eye className="w-4 h-4" />
              )}
            </button>
          </div>
          <button
            type="submit"
            disabled={draftApiKey.trim() === apiKey}
            className="shrink-0 inline-flex items-center justify-center gap-1.5 rounded-lg border border-border bg-primary text-primary-foreground px-4 py-2 text-sm font-medium transition-all hover:opacity-90 disabled:opacity-50 disabled:cursor-not-allowed cursor-pointer"
          >
            Apply
          </button>
          <button
            type="button"
            disabled={!draftApiKey && !apiKey}
            onClick={() => {
              setDraftApiKey("");
              setApiKey("");
            }}
            className="shrink-0 inline-flex items-center justify-center gap-1.5 rounded-lg border border-border bg-muted/50 px-4 py-2 text-sm font-medium text-muted-foreground transition-all hover:text-foreground hover:bg-muted disabled:opacity-50 disabled:cursor-not-allowed cursor-pointer"
          >
            Clear
          </button>
        </div>
        {apiKey && (
          <p className="text-[11px] font-mono text-muted-foreground">
            Using key: {maskApiKey(apiKey)}
          </p>
        )}
      </form>

      {/* Loading */}
      {isLoading && (
        <div className="flex flex-col items-center justify-center py-24 gap-4">
          <div className="relative w-12 h-12">
            <div className="absolute inset-0 rounded-full border-[3px] border-muted" />
            <div className="absolute inset-0 rounded-full border-[3px] border-primary border-t-transparent animate-spin" />
          </div>
          <p className="text-sm text-muted-foreground">Loading session info…</p>
        </div>
      )}

      {/* Error */}
      {isError && !isLoading && !introspectResponse && (
        <div className="rounded-xl border border-destructive/30 bg-destructive/5 p-8 flex flex-col items-center gap-4 text-center">
          <div className="w-11 h-11 rounded-full bg-destructive/10 flex items-center justify-center">
            <AlertCircle className="w-5 h-5 text-destructive" />
          </div>
          <div className="space-y-0.5">
            <p className="text-sm font-semibold text-foreground">
              Failed to introspect
            </p>
            <p className="text-xs text-muted-foreground">
              {(error as Error)?.message ?? "An unexpected error occurred."}
            </p>
          </div>
          <button
            type="button"
            onClick={() => refetch()}
            className="inline-flex items-center gap-1.5 text-xs font-medium px-4 py-2 rounded-lg border border-border bg-background text-foreground hover:bg-muted transition-all shadow-sm"
          >
            <RefreshCw className="w-3.5 h-3.5" /> Try again
          </button>
        </div>
      )}

      {!isLoading && introspectError && (
        <div className="rounded-xl border border-destructive/30 bg-destructive/5 p-8 flex flex-col items-center gap-4 text-center">
          <div className="w-11 h-11 rounded-full bg-destructive/10 flex items-center justify-center">
            <AlertCircle className="w-5 h-5 text-destructive" />
          </div>
          <div className="space-y-2 max-w-md w-full">
            <p className="text-sm font-semibold text-foreground">
              Introspect failed
            </p>
            <p className="text-xs text-muted-foreground">
              {introspectError.message ||
                "Unable to introspect this credential."}
            </p>
            {introspectError.code > 0 && (
              <div className="flex flex-wrap justify-center gap-2 pt-1">
                <span className="text-[10px] font-mono px-2 py-1 rounded-md border border-border/60 bg-background text-muted-foreground">
                  HTTP {introspectError.code}
                </span>
              </div>
            )}
            {introspectError.trace?.length ? (
              <details className="mt-3 text-left">
                <summary className="cursor-pointer text-[11px] font-medium text-muted-foreground hover:text-foreground select-none text-center">
                  Technical details
                </summary>
                <pre className="mt-2 max-w-full overflow-x-auto rounded-lg border border-border/60 bg-background p-3 text-left text-[11px] font-mono leading-relaxed text-muted-foreground">
                  {introspectError.trace.join("\n")}
                </pre>
              </details>
            ) : null}
          </div>
          <button
            type="button"
            onClick={() => refetch()}
            className="inline-flex items-center gap-1.5 text-xs font-medium px-4 py-2 rounded-lg border border-border bg-background text-foreground hover:bg-muted transition-all shadow-sm"
          >
            <RefreshCw className="w-3.5 h-3.5" /> Try again
          </button>
        </div>
      )}

      {/* Content */}
      {introspectResponse && !isLoading && (
        <div className="flex flex-col gap-5">
          {/* Card + panels row */}
          <div className="flex flex-col lg:flex-row lg:items-start gap-5">
            <div className="w-full flex justify-center lg:block lg:w-75 lg:shrink-0">
              <div className="min-w-75 w-full">
                <ModernIntrospect
                  data={{
                    cred: {
                      id: introspectResponse.cred.id,
                      type: introspectResponse.cred.type,
                    },
                    subject: {
                      id: introspectResponse.subject.id,
                      project_id: introspectResponse.subject.project_id,
                      email: introspectResponse.subject.email,
                      type: introspectResponse.subject.type,
                      metadata: Object.values(
                        introspectResponse.subject.metadata ?? {},
                      ).map(String),
                    },
                  }}
                />
              </div>
            </div>
          </div>

          {/* Raw JSON */}
          {showRaw && (
            <div className="rounded-xl border border-border/60 bg-card shadow-sm overflow-hidden">
              <div className="px-4 py-2.5 border-b border-border/60 flex items-center justify-between gap-3">
                <span className="text-[10px] font-bold uppercase tracking-wider text-muted-foreground">
                  Raw JSON
                </span>
                <CopyButton
                  json={JSON.stringify(introspectResponse, null, 2)}
                />
              </div>
              <pre className="p-4 text-[11px] font-mono leading-relaxed text-foreground overflow-x-auto whitespace-pre-wrap break-all max-h-80 overflow-y-auto">
                {JSON.stringify(introspectResponse, null, 2)}
              </pre>
            </div>
          )}
        </div>
      )}
    </div>
  );
}
