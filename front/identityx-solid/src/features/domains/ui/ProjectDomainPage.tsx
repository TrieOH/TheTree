import { assertDataResponse } from "@/shared/lib/api-response";
import { DomainVerification } from "./DomainVerification";
import { useQuery } from "@trieoh/front-core-solid";
import { getFieldErrors } from "@trieoh/front-core-solid/effect-schema";
import { setProjectDomain } from "@trieoh/identityx-api";
import { Badge, Button, InputLabel, toast } from "@trieoh/ui-solid";
import { createSignal, Show } from "solid-js";
import AlertTriangle from "~icons/lucide/alert-triangle";
import Globe from "~icons/lucide/globe";
import Pencil from "~icons/lucide/pencil";
import Save from "~icons/lucide/save";
import Trash2 from "~icons/lucide/trash-2";
import { accessInput } from "@/features/admin/shell/AccessFields";
import { httpMessage } from "@/features/admin/shell/errors";
import { Panel } from "@/features/admin/shell/Panel";
import { projectQueryOptions } from "@/features/projects/api";
import { syncProjectCaches } from "@/features/projects/api/cache";
import { appQueryClient } from "@/shared/lib/query-client";
import { domainSchema, formatTimestamp } from "../model";
import { RemoveDomainDialog } from "./RemoveDomainDialog";

export function ProjectDomainPage(props: {
  projectId: string;
  organizationId?: string;
}) {
  const query = useQuery(() =>
    projectQueryOptions(props.projectId, props.organizationId),
  );
  const project = () => query().data;

  const [draft, setDraft] = createSignal<{
    projectId: string;
    domain: string;
  }>();
  const [domainError, setDomainError] = createSignal<string>();
  const [saving, setSaving] = createSignal(false);
  const [removing, setRemoving] = createSignal(false);
  const [editing, setEditing] = createSignal(false);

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
      assertDataResponse(res);
      syncProjectCaches(appQueryClient, res.data, props.organizationId);
      setDraft(undefined);
      setEditing(false);
      toast.success("Domain saved. Publish the TXT record below to verify.");
    } catch (err) {
      toast.error(httpMessage(err) ?? "Failed to update domain.");
    } finally {
      setSaving(false);
    }
  }

  return (
    <Panel query={query} what="the domain">
      {(current) => (
        <div class="flex flex-col gap-5">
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
                Verified domains are included in JWT tokens minted for this
                project and re-checked daily.
              </p>
            </div>
          </div>
          <div class="overflow-hidden rounded-xl border border-border bg-card">
            <Show
              when={!current().domain || editing()}
              fallback={
                <div class="flex items-center justify-between gap-3 p-4 sm:px-5">
                  <div class="flex min-w-0 items-center gap-3">
                    <span class="flex size-9 shrink-0 items-center justify-center rounded-lg border border-border bg-background/60 text-muted-foreground">
                      <Globe class="size-4" aria-hidden="true" />
                    </span>
                    <div class="min-w-0">
                      <p class="truncate font-mono text-sm font-semibold text-foreground">
                        {current().domain}
                      </p>
                      <p class="text-xs text-muted-foreground">
                        {isVerified()
                          ? `Verified ${formatTimestamp(current().domain_verified_at)}`
                          : "Waiting for DNS TXT verification"}
                      </p>
                    </div>
                  </div>
                  <div class="flex shrink-0 items-center gap-1 sm:gap-1.5">
                    <Button
                      type="button"
                      variant="outline"
                      size="sm"
                      class="max-sm:border-transparent max-sm:bg-transparent max-sm:px-2.5"
                      onClick={() => setEditing(true)}
                    >
                      <Pencil class="size-3.5" aria-hidden="true" />
                      <span class="max-sm:sr-only">Change</span>
                    </Button>
                    <Button
                      type="button"
                      variant="ghost"
                      size="sm"
                      aria-label="Remove domain"
                      class="px-2.5 text-destructive hover:text-destructive"
                      onClick={() => setRemoving(true)}
                    >
                      <Trash2 class="size-3.5" aria-hidden="true" />
                    </Button>
                  </div>
                </div>
              }
            >
              <form
                onSubmit={(e) => void saveDomain(e)}
                class="flex flex-col gap-4 p-4 sm:p-5"
              >
                <div class="flex flex-col gap-1.5">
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
                  <p class="px-0.5 text-xs text-muted-foreground">
                    {editing()
                      ? "Changing the hostname drops any existing verification."
                      : "Enter a bare hostname (e.g. app.example.com)."}
                  </p>
                </div>
                <div class="flex items-center justify-end gap-2">
                  <Show when={editing() || isDirty()}>
                    <Button
                      type="button"
                      variant="outline"
                      size="sm"
                      disabled={saving()}
                      onClick={() => {
                        setDraft(undefined);
                        setDomainError(undefined);
                        setEditing(false);
                      }}
                    >
                      Cancel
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
              </form>
            </Show>
            <Show when={isFailingRecheck()}>
              <div class="flex items-start gap-2.5 border-t border-warning/25 bg-warning/10 px-4 py-3 text-xs text-warning sm:px-5">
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
            <Show when={!current().domain}>
              <div class="border-t border-border bg-background/30 px-4 py-5 sm:px-5">
                <div class="flex flex-col gap-3 sm:flex-row sm:items-center sm:justify-between">
                  <div class="flex items-start gap-3">
                    <span class="flex size-8 shrink-0 items-center justify-center rounded-lg border border-border bg-card text-muted-foreground">
                      <Globe class="size-4" aria-hidden="true" />
                    </span>
                    <div class="space-y-0.5">
                      <p class="text-xs font-medium text-foreground">
                        How domain verification works
                      </p>
                      <p class="text-xs text-muted-foreground">
                        1. Save a hostname above · 2. Publish the generated TXT
                        record in your DNS · 3. Click Verify.
                      </p>
                    </div>
                  </div>
                </div>
              </div>
            </Show>

            <DomainVerification project={current()} dirty={isDirty()} />
          </div>

          <Show when={removing()}>
            <RemoveDomainDialog
              project={current()}
              organizationId={props.organizationId}
              close={() => setRemoving(false)}
            />
          </Show>
        </div>
      )}
    </Panel>
  );
}
