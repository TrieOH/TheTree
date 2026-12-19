import { useQuery } from "@trieoh/front-core-solid";
import { getFieldErrors } from "@trieoh/front-core-solid/effect-schema";
import { setProjectDomain, verifyProjectDomain } from "@trieoh/identityx-api";
import {
  Badge,
  Button,
  CopyButton,
  InputLabel,
  toast,
} from "@trieoh/ui-solid";
import { createSignal, Show } from "solid-js";
import AlertTriangle from "~icons/lucide/alert-triangle";
import CheckCircle2 from "~icons/lucide/check-circle-2";
import RefreshCw from "~icons/lucide/refresh-cw";
import Save from "~icons/lucide/save";
import Trash2 from "~icons/lucide/trash-2";
import { accessInput } from "@/features/admin/shell/AccessFields";
import { httpMessage } from "@/features/admin/shell/errors";
import { scopedProjectsQueryOptions } from "@/features/projects/api";
import {
  domainSchema,
  formatTimestamp,
  updateCachedProject,
} from "../model";
import { RemoveDomainDialog } from "./RemoveDomainDialog";

export function ProjectDomainPage(props: {
  projectId: string;
  organizationId?: string;
}) {
  const projectsQuery = useQuery(() =>
    scopedProjectsQueryOptions(props.organizationId),
  );
  const project = () =>
    projectsQuery().data?.find((item) => item.id === props.projectId);

  const [draft, setDraft] = createSignal<{
    projectId: string;
    domain: string;
  }>();
  const [domainError, setDomainError] = createSignal<string>();
  const [saving, setSaving] = createSignal(false);
  const [verifying, setVerifying] = createSignal(false);
  const [removing, setRemoving] = createSignal(false);

  const currentDomain = () => project()?.domain ?? "";
  const domainValue = () => {
    const d = draft();
    return d?.projectId === props.projectId ? d.domain : currentDomain();
  };
  const setDomainValue = (domain: string) => {
    setDraft({ projectId: props.projectId, domain });
    setDomainError(undefined);
  };

  const isDirty = () => domainValue().trim() !== currentDomain();
  const isVerified = () => Boolean(project()?.domain_verified_at);
  const isFailingRecheck = () =>
    Boolean(project()?.domain_verified_at && project()?.domain_check_failed_at);

  async function saveDomain(e: SubmitEvent) {
    e.preventDefault();
    if (saving()) return;
    const parsed = domainSchema.safeParse({ domain: domainValue().trim() });
    if (!parsed.success) {
      const errors = getFieldErrors<{ domain: string }>(parsed);
      setDomainError(errors.domain ?? "Enter a domain hostname.");
      return;
    }

    setSaving(true);
    try {
      const res = await setProjectDomain(props.projectId, {
        domain: domainValue().trim(),
      });
      if (res.status !== 200) {
        toast.error(httpMessage(res) ?? "Failed to update domain.");
        return;
      }
      updateCachedProject(res.data, props.organizationId);
      setDraft(undefined);
      toast.success("Domain saved. Add the TXT record below to verify it.");
    } catch (err) {
      toast.error(httpMessage(err) ?? "Failed to update domain.");
    } finally {
      setSaving(false);
    }
  }

  async function verify() {
    if (verifying()) return;
    setVerifying(true);
    try {
      const res = await verifyProjectDomain(props.projectId);
      if (res.status !== 200) {
        toast.error(httpMessage(res) ?? "Domain verification failed.");
        return;
      }
      updateCachedProject(res.data, props.organizationId);
      toast.success("Domain verified.");
    } catch (err) {
      toast.error(httpMessage(err) ?? "Domain verification failed.");
    } finally {
      setVerifying(false);
    }
  }

  return (
    <Show when={project()}>
      {(current) => (
        <div class="flex flex-col gap-5">
          {/* Header */}
          <div class="flex flex-wrap items-center justify-between gap-3">
            <div>
              <div class="flex items-center gap-2">
                <h1 class="font-heading text-xl font-semibold tracking-tight">
                  Domain
                </h1>
                <Show
                  when={current().domain}
                  fallback={<Badge variant="muted">Not configured</Badge>}
                >
                  <Show
                    when={isVerified()}
                    fallback={
                      <Badge variant="warning">Pending verification</Badge>
                    }
                  >
                    <Show
                      when={isFailingRecheck()}
                      fallback={<Badge variant="success">Verified</Badge>}
                    >
                      <Badge variant="warning">Re-check failing</Badge>
                    </Show>
                  </Show>
                </Show>
              </div>
              <p class="mt-0.5 text-xs text-muted-foreground">
                Verify a custom hostname for this project using a DNS TXT
                record.
              </p>
            </div>
          </div>

          {/* Domain hostname card */}
          <form
            onSubmit={(e) => void saveDomain(e)}
            class="overflow-hidden rounded-xl border border-border bg-card"
          >
            <div class="flex flex-col gap-4 p-4 sm:p-5">
              <InputLabel
                label="Hostname"
                name="project-domain"
                type="text"
                placeholder="app.example.com"
                value={domainValue()}
                disabled={saving()}
                onInput={(e) => setDomainValue(e.currentTarget.value)}
                error={domainError()}
                {...accessInput}
              />
              <p class="text-xs text-muted-foreground">
                Enter a bare hostname (a full URL is automatically stripped to
                its host). Changing the domain drops any existing verification.
              </p>

              <Show when={isFailingRecheck()}>
                <div class="flex items-start gap-2.5 rounded-lg border border-warning/30 bg-warning/10 px-3 py-2.5 text-xs text-warning">
                  <AlertTriangle
                    class="mt-0.5 size-4 shrink-0"
                    aria-hidden="true"
                  />
                  <span>
                    Daily DNS re-check has been failing since{" "}
                    <strong>
                      {formatTimestamp(current().domain_check_failed_at)}
                    </strong>
                    . Keep the TXT record published or the domain will revert to
                    unverified after 7 days.
                  </span>
                </div>
              </Show>

              <Show when={isVerified() && !isFailingRecheck()}>
                <div class="flex flex-wrap items-center gap-x-4 gap-y-1 text-xs text-muted-foreground">
                  <span class="inline-flex items-center gap-1.5 text-success">
                    <CheckCircle2 class="size-3.5" aria-hidden="true" />
                    Verified {formatTimestamp(current().domain_verified_at)}
                  </span>
                  <Show when={current().domain_checked_at}>
                    <span>
                      Last checked{" "}
                      {formatTimestamp(current().domain_checked_at)}
                    </span>
                  </Show>
                </div>
              </Show>
            </div>

            <div class="flex flex-wrap items-center justify-between gap-2 border-t border-border bg-background/30 px-4 py-3 sm:px-5">
              <div>
                <Show when={current().domain}>
                  <Button
                    type="button"
                    variant="ghost"
                    size="sm"
                    disabled={saving()}
                    onClick={() => setRemoving(true)}
                  >
                    <Trash2 class="size-3.5 text-destructive" aria-hidden="true" />
                    Remove domain
                  </Button>
                </Show>
              </div>
              <div class="flex items-center gap-2">
                <Show when={isDirty()}>
                  <Button
                    type="button"
                    variant="ghost"
                    size="sm"
                    disabled={saving()}
                    onClick={() => {
                      setDraft(undefined);
                      setDomainError(undefined);
                    }}
                  >
                    Discard
                  </Button>
                </Show>
                <Button
                  type="submit"
                  size="sm"
                  disabled={!isDirty() || saving()}
                >
                  <Save class="size-3.5" aria-hidden="true" />
                  {saving() ? "Saving..." : "Save domain"}
                </Button>
              </div>
            </div>
          </form>

          {/* DNS TXT Record verification card */}
          <Show when={current().domain ? current().domain_record : undefined}>
            {(record) => (
              <div class="overflow-hidden rounded-xl border border-border bg-card">
                <div class="flex flex-wrap items-center justify-between gap-2 border-b border-border px-4 py-3 sm:px-5">
                  <div>
                    <h2 class="font-heading text-sm font-semibold tracking-tight">
                      DNS verification record
                    </h2>
                    <p class="text-xs text-muted-foreground">
                      Publish this TXT record at your DNS provider, then click
                      Verify.
                    </p>
                  </div>
                  <Button
                    type="button"
                    variant={isVerified() ? "outline" : "default"}
                    size="sm"
                    disabled={verifying() || isDirty()}
                    onClick={() => void verify()}
                  >
                    <RefreshCw
                      class={`size-3.5 ${verifying() ? "animate-spin" : ""}`}
                      aria-hidden="true"
                    />
                    {verifying()
                      ? "Verifying..."
                      : isVerified()
                        ? "Re-verify"
                        : "Verify domain"}
                  </Button>
                </div>

                <div class="divide-y divide-border text-xs">
                  <div class="grid grid-cols-1 gap-1 px-4 py-3 sm:grid-cols-[100px_1fr] sm:items-center sm:px-5">
                    <span class="font-medium text-muted-foreground">Type</span>
                    <span class="font-mono font-semibold text-foreground">
                      {record().type}
                    </span>
                  </div>
                  <div class="grid grid-cols-1 gap-1 px-4 py-3 sm:grid-cols-[100px_1fr] sm:items-center sm:px-5">
                    <span class="font-medium text-muted-foreground">Name</span>
                    <div class="flex items-center justify-between gap-2">
                      <code class="break-all font-mono text-foreground">
                        {record().name}
                      </code>
                      <CopyButton
                        text={record().name}
                        label="Copy record name"
                        copiedLabel="Copied"
                      />
                    </div>
                  </div>
                  <div class="grid grid-cols-1 gap-1 px-4 py-3 sm:grid-cols-[100px_1fr] sm:items-center sm:px-5">
                    <span class="font-medium text-muted-foreground">Value</span>
                    <div class="flex items-center justify-between gap-2">
                      <code class="break-all font-mono text-foreground">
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
              </div>
            )}
          </Show>

          <Show when={removing()}>
            <RemoveDomainDialog
              project={current()}
              organizationId={props.organizationId}
              close={() => setRemoving(false)}
            />
          </Show>
        </div>
      )}
    </Show>
  );
}
