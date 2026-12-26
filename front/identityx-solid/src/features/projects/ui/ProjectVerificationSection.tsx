import { useQuery } from "@trieoh/front-core-solid";
import { sendSupportEmailConfirmation } from "@trieoh/identityx-api";
import type {
  GraceReason,
  Project,
  ProjectRequirement,
  ProjectVerification,
} from "@trieoh/identityx-api/schemas";
import { Link } from "@tanstack/solid-router";
import { Badge, Button, Meter, cn, toast } from "@trieoh/ui-solid";
import type { QueryObserverResult } from "@tanstack/query-core";
import { For, Show, createSignal, type Accessor } from "solid-js";
import AlertTriangle from "~icons/lucide/alert-triangle";
import ArrowRight from "~icons/lucide/arrow-right";
import CheckCircle2 from "~icons/lucide/check-circle-2";
import Circle from "~icons/lucide/circle";
import Clock from "~icons/lucide/clock";
import Mail from "~icons/lucide/mail";
import Trash2 from "~icons/lucide/trash-2";
import { httpMessage } from "@/features/admin/shell/errors";
import { LoadError } from "@/features/admin/shell/LoadError";
import { Field, SettingsForm, value } from "@/features/admin/shell/Settings";
import { formatTimestamp } from "@/features/domains/model";
import { projectLegalIdentityQueryOptions } from "../api";
import {
  deleteProjectDataProtectionContact,
  saveProjectDataProtectionContact,
  saveProjectLegalIdentity,
} from "../api/mutations";
import type { ProjectSectionRoute } from "../model/navigation";

const REQUIREMENTS: Record<
  ProjectRequirement,
  { label: string; to?: ProjectSectionRoute }
> = {
  verified_domain: {
    label: "Verified domain",
    to: "/admin/projects/$projectID/domain",
  },
  terms: {
    label: "Published terms of service",
    to: "/admin/projects/$projectID/tos",
  },
  privacy_policy: {
    label: "Published privacy policy",
    to: "/admin/projects/$projectID/tos",
  },
  legal_identity: { label: "Legal identity" },
  support_email: { label: "Confirmed support email" },
  data_protection_contact: { label: "Data protection contact" },
  agreement: { label: "Accepted project agreement" },
};

const GRACE_REASONS: Record<GraceReason, string> = {
  existing_project: "This project existed before verification was required.",
  requirement_lost: "This project stopped meeting a requirement.",
};

export function ProjectVerificationSection(props: {
  project: Project;
  isOwner: boolean;
  verification: Accessor<QueryObserverResult<ProjectVerification | null, Error>>;
}) {
  const [sendingConfirm, setSendingConfirm] = createSignal(false);
  const [removingDpo, setRemovingDpo] = createSignal(false);

  const legalIdentityQuery = useQuery(() =>
    projectLegalIdentityQueryOptions(props.project.id, props.isOwner),
  );

  async function handleSendSupportConfirmation() {
    setSendingConfirm(true);
    try {
      await sendSupportEmailConfirmation(props.project.id);
      toast.success("Confirmation email sent to the support address.");
    } catch (err) {
      toast.error(httpMessage(err) ?? "Failed to send confirmation email.");
    } finally {
      setSendingConfirm(false);
    }
  }

  async function saveLegalIdentity(data: FormData) {
    await saveProjectLegalIdentity(props.project.id, {
      legal_name: value(data, "legal_name"),
      tax_id: value(data, "tax_id"),
    });
    toast.success("Legal identity saved.");
  }

  async function saveDpo(data: FormData) {
    await saveProjectDataProtectionContact(props.project.id, {
      name: value(data, "dpo_name"),
      email: value(data, "dpo_email"),
    });
    toast.success("Data protection contact saved.");
  }

  async function handleRemoveDpo() {
    setRemovingDpo(true);
    try {
      await deleteProjectDataProtectionContact(props.project.id);
      toast.success("Data protection contact removed.");
    } catch (err) {
      toast.error(httpMessage(err) ?? "Failed to remove contact.");
    } finally {
      setRemovingDpo(false);
    }
  }

  const nearLimit = () => {
    const v = props.verification().data;
    if (!v || v.verified) return false;
    return v.users >= Math.max(1, v.user_limit - 10);
  };

  return (
    <div class="flex flex-col gap-5">
      <Show when={props.verification().isError && !props.verification().data}>
        <LoadError
          what="the verification checklist"
          error={props.verification().error}
          onRetry={() => void props.verification().refetch()}
        />
      </Show>
      <Show when={props.verification().data}>
        {(v) => (
          <section class="overflow-hidden rounded-2xl border border-border bg-card text-sm">
            <div class="flex flex-wrap items-center justify-between gap-3 border-b border-border px-4 py-4 sm:px-5">
              <div>
                <h2 class="font-heading text-sm font-semibold tracking-tight text-foreground">
                  Verification checklist
                </h2>
                <p class="mt-0.5 text-xs text-muted-foreground">
                  {v().verified
                    ? "This project meets every requirement."
                    : `Unverified projects are limited to ${v().user_limit} users.`}
                </p>
              </div>
              <Badge variant={v().verified ? "success" : "warning"}>
                {v().verified ? "Verified" : "Unverified"}
              </Badge>
            </div>

            <Show when={!v().verified}>
              <div class="space-y-4 border-b border-border p-4 sm:p-5">
                <Meter
                  class="[&>div:first-child]:text-xs"
                  label="Users"
                  valueLabel={`${v().users} of ${v().user_limit}`}
                  value={v().users}
                  max={v().user_limit}
                  tone={nearLimit() || !v().sign_ups_open ? "warning" : "accent"}
                />
                <Show when={nearLimit() || !v().sign_ups_open}>
                  <div class="flex items-start gap-2.5 rounded-xl border border-warning/40 bg-warning/10 px-3.5 py-3 text-xs">
                    <AlertTriangle
                      class="mt-0.5 size-4 shrink-0 text-warning"
                      aria-hidden="true"
                    />
                    <div class="space-y-0.5">
                      <p class="font-medium text-foreground">
                        {!v().sign_ups_open
                          ? "Sign-ups are currently closed"
                          : `Approaching the ${v().user_limit}-user limit`}
                      </p>
                      <p class="text-muted-foreground">
                        Complete the requirements below so new users can
                        continue signing up.
                      </p>
                    </div>
                  </div>
                </Show>
              </div>
            </Show>

            <Show when={v().grace}>
              {(grace) => (
                <div class="flex items-start gap-2.5 border-b border-border bg-background/30 px-4 py-3 text-xs text-muted-foreground sm:px-5">
                  <Clock class="mt-px size-3.5 shrink-0" aria-hidden="true" />
                  <p>
                    {GRACE_REASONS[grace().reason]} Its grace period ends{" "}
                    <strong class="font-medium text-foreground">
                      {formatTimestamp(grace().ends_at)}
                    </strong>
                    .
                  </p>
                </div>
              )}
            </Show>

            <ul class="divide-y divide-border">
              <For each={v().requirements}>
                {(req) => (
                  <li class="flex min-h-11 items-center gap-3 px-4 py-2 sm:px-5">
                    <Show
                      when={req.met}
                      fallback={
                        <Circle
                          class="size-4 shrink-0 text-muted-foreground/60"
                          aria-hidden="true"
                        />
                      }
                    >
                      <CheckCircle2
                        class="size-4 shrink-0 text-success"
                        aria-hidden="true"
                      />
                    </Show>
                    <span
                      class={cn(
                        "min-w-0 flex-1",
                        req.met ? "text-muted-foreground" : "font-medium",
                      )}
                    >
                      {REQUIREMENTS[req.requirement]?.label ??
                        req.requirement.replaceAll("_", " ")}
                    </span>
                    <Show
                      when={!req.met && REQUIREMENTS[req.requirement]?.to}
                      fallback={
                        <span class="text-xs text-muted-foreground">
                          {req.met ? "Met" : "Pending"}
                        </span>
                      }
                    >
                      {(to) => (
                        <Link
                          to={to()}
                          params={{ projectID: props.project.id }}
                          search={{
                            org: props.project.organization_id ?? undefined,
                          }}
                          class="inline-flex items-center gap-1 text-xs font-medium text-accent hover:underline"
                        >
                          Set up
                          <ArrowRight class="size-3" aria-hidden="true" />
                        </Link>
                      )}
                    </Show>
                  </li>
                )}
              </For>
            </ul>

            <Show when={props.project.support_email}>
              <div class="flex flex-wrap items-center justify-between gap-3 border-t border-border bg-background/30 px-4 py-3 sm:px-5">
                <div class="min-w-0 text-xs">
                  <p class="text-muted-foreground">Support email</p>
                  <p class="truncate font-medium text-foreground">
                    {props.project.support_email}
                  </p>
                </div>
                <Show
                  when={!props.project.support_email_confirmed_at}
                  fallback={<Badge variant="success">Confirmed</Badge>}
                >
                  <Button
                    type="button"
                    variant="outline"
                    size="sm"
                    disabled={sendingConfirm()}
                    onClick={() => void handleSendSupportConfirmation()}
                  >
                    <Mail class="size-3.5" aria-hidden="true" />
                    {sendingConfirm() ? "Sending…" : "Send confirmation email"}
                  </Button>
                </Show>
              </div>
            </Show>
          </section>
        )}
      </Show>

      <Show when={props.isOwner}>
        <SettingsForm
          title="Legal identity"
          description="Legal name and CPF or CNPJ used to verify the project. Only the project owner sees them."
          onSave={saveLegalIdentity}
          action="Save legal identity"
        >
          <div class="grid gap-4 sm:grid-cols-2">
            <Field
              name="legal_name"
              label="Legal name"
              required
              max={200}
              initial={legalIdentityQuery().data?.legal_name ?? ""}
            />
            <Field
              name="tax_id"
              label="CPF or CNPJ"
              required
              hint={
                <Show
                  when={legalIdentityQuery().data?.tax_id}
                  fallback="Alphanumeric CNPJs are supported."
                >
                  {(taxId) => (
                    <>
                      Current: <span class="font-mono">{taxId()}</span>. Enter
                      it again to save.
                    </>
                  )}
                </Show>
              }
            />
          </div>
        </SettingsForm>
      </Show>

      <SettingsForm
        title="Data protection contact"
        description="Public contact (DPO or privacy team) shown on your project’s privacy policy."
        onSave={saveDpo}
        action="Save contact"
        secondaryAction={
          <Show when={props.project.data_protection_contact}>
            <Button
              type="button"
              variant="ghost"
              class="px-2.5 text-destructive hover:text-destructive"
              disabled={removingDpo()}
              onClick={() => void handleRemoveDpo()}
            >
              <Trash2 class="size-3.5" aria-hidden="true" />
              {removingDpo() ? "Removing…" : "Remove contact"}
            </Button>
          </Show>
        }
      >
        <div class="grid gap-4 sm:grid-cols-2">
          <Field
            name="dpo_name"
            label="Contact name or team"
            required
            max={200}
            initial={props.project.data_protection_contact?.name ?? ""}
          />
          <Field
            name="dpo_email"
            type="email"
            label="Contact email"
            required
            initial={props.project.data_protection_contact?.email ?? ""}
          />
        </div>
      </SettingsForm>
    </div>
  );
}
