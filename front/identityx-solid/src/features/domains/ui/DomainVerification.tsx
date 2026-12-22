import { assertDataResponse } from "@/shared/lib/api-response";
import { verifyProjectDomain } from "@trieoh/identityx-api";
import type { Project } from "@trieoh/identityx-api/schemas";
import { Badge, Button, CopyButton, toast } from "@trieoh/ui-solid";
import { createSignal, Show } from "solid-js";
import CheckCircle2 from "~icons/lucide/check-circle-2";
import ChevronDown from "~icons/lucide/chevron-down";
import RefreshCw from "~icons/lucide/refresh-cw";
import { httpMessage } from "@/features/admin/shell/errors";
import { syncProjectCaches } from "@/features/projects/api/cache";
import { appQueryClient } from "@/shared/lib/query-client";
import { formatTimestamp } from "../model";

export function DomainVerification(props: {
  project: Project;
  dirty: boolean;
}) {
  const [verifying, setVerifying] = createSignal(false);
  const [recordOpen, setRecordOpen] = createSignal(false);
  const isVerified = () => Boolean(props.project.domain_verified_at);
  const isFailingRecheck = () => Boolean(props.project.domain_check_failed_at);
  const showRecordBody = () =>
    !isVerified() || isFailingRecheck() || recordOpen();
  const verifyLabel = () => (isVerified() ? "Re-verify" : "Verify domain");
  async function verify() {
    if (verifying()) return;
    setVerifying(true);
    try {
      const res = await verifyProjectDomain(props.project.id);
      assertDataResponse(res);
      syncProjectCaches(appQueryClient, res.data);
      toast.success("Domain verified.");
    } catch (err) {
      toast.error(httpMessage(err) ?? "Domain verification failed.");
    } finally {
      setVerifying(false);
    }
  }

  return (
    <Show when={props.project.domain ? props.project.domain_record : undefined}>
      {(record) => (
        <div class="border-t border-border">
          <div class="flex flex-wrap items-center justify-between gap-2 bg-background/30 px-4 py-3 sm:px-5">
            <div class="flex flex-wrap items-center gap-x-3 gap-y-1 text-xs">
              <Show
                when={isVerified() && !isFailingRecheck()}
                fallback={
                  <span class="font-medium text-foreground">
                    DNS verification record
                  </span>
                }
              >
                <span class="inline-flex items-center gap-1.5 font-medium text-success">
                  <CheckCircle2 class="size-3.5" aria-hidden="true" />
                  Verified {formatTimestamp(props.project.domain_verified_at)}
                </span>
                <Show when={props.project.domain_checked_at}>
                  <span class="text-muted-foreground">
                    · Last checked{" "}
                    {formatTimestamp(props.project.domain_checked_at)}
                  </span>
                </Show>
              </Show>
            </div>

            <div class="flex items-center gap-2">
              <Show when={isVerified() && !isFailingRecheck()}>
                <Button
                  type="button"
                  variant="ghost"
                  size="sm"
                  onClick={() => setRecordOpen((v) => !v)}
                >
                  {recordOpen() ? "Hide TXT" : "Show TXT"}
                  <ChevronDown
                    class={`size-3.5 transition-transform ${recordOpen() ? "rotate-180" : ""}`}
                    aria-hidden="true"
                  />
                </Button>
              </Show>
              <Button
                type="button"
                variant={isVerified() ? "outline" : "default"}
                size="sm"
                disabled={verifying() || props.dirty}
                onClick={() => void verify()}
              >
                <RefreshCw
                  class={`size-3.5 ${verifying() ? "animate-spin" : ""}`}
                  aria-hidden="true"
                />
                {verifying() ? "Verifying..." : verifyLabel()}
              </Button>
            </div>
          </div>

          <Show when={showRecordBody()}>
            <div class="border-t border-border">
              <div class="hidden grid-cols-[64px_minmax(0,1fr)_minmax(0,1.2fr)] gap-4 border-b border-border bg-background/40 px-5 py-2 text-xs font-medium uppercase tracking-wider text-muted-foreground sm:grid">
                <span>Type</span>
                <span>Name</span>
                <span>Value</span>
              </div>

              <div class="grid grid-cols-1 gap-3 px-4 py-3.5 text-xs sm:grid-cols-[64px_minmax(0,1fr)_minmax(0,1.2fr)] sm:items-center sm:gap-4 sm:px-5">
                <div class="flex items-center justify-between sm:block">
                  <span class="font-medium text-muted-foreground sm:hidden">
                    Type
                  </span>
                  <Badge variant="muted" class="font-mono">
                    {record().type}
                  </Badge>
                </div>

                <div class="flex flex-col gap-1 sm:flex-row sm:items-center sm:gap-1.5">
                  <span class="font-medium text-muted-foreground sm:hidden">
                    Name
                  </span>
                  <div class="flex min-w-0 items-center justify-between gap-1.5 sm:w-full">
                    <code class="break-all font-mono text-xs text-foreground">
                      {record().name}
                    </code>
                    <CopyButton
                      text={record().name}
                      label="Copy record name"
                      copiedLabel="Copied"
                    />
                  </div>
                </div>

                <div class="flex flex-col gap-1 sm:flex-row sm:items-center sm:gap-1.5">
                  <span class="font-medium text-muted-foreground sm:hidden">
                    Value
                  </span>
                  <div class="flex min-w-0 items-center justify-between gap-1.5 sm:w-full">
                    <code class="break-all font-mono text-xs text-foreground">
                      {record().value}
                    </code>
                    <CopyButton
                      text={record().value}
                      label="Copy record value"
                      copiedLabel="Copied"
                    />
                  </div>
                </div>
              </div>

              <Show when={!isVerified()}>
                <p class="border-t border-border/60 bg-background/20 px-4 py-2.5 text-xs text-muted-foreground sm:px-5">
                  DNS changes can take a few minutes to propagate before
                  verification succeeds.
                </p>
              </Show>
            </div>
          </Show>
        </div>
      )}
    </Show>
  );
}
