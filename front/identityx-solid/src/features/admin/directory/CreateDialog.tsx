import { handlePattern } from "@/features/profiles/api/handle";
import { checkHandle, handleHelp } from "../shell/Settings";
import { createOrganization, createProject } from "@trieoh/identityx-api";
import type { MyOrganization, Project } from "@trieoh/identityx-api/schemas";
import { organizationKeys } from "@/features/organizations/api/query-keys";
import { projectKeys } from "@/features/projects/api/query-keys";
import { appQueryClient } from "@/shared/lib/query-client";
import { Button, Dialog, InputLabel, toast } from "@trieoh/ui-solid";
import { Show, createSignal, createUniqueId } from "solid-js";
import Building from "~icons/lucide/building-2";
import Layers from "~icons/lucide/layers";
import Globe from "~icons/lucide/globe";
import { httpMessage, httpStatus } from "../shell/errors";

export type DirectoryProps = {
  kind: "organization" | "project";
  organizationId?: string;
};

function suggestSlug(name: string) {
  return name
    .normalize("NFD")
    .replace(/[\u0300-\u036f]/g, "")
    .toLowerCase()
    .replace(/[^a-z0-9]+/g, "-")
    .slice(0, 32)
    .replace(/^-|-$/g, "");
}

export function CreateDialog(
  props: DirectoryProps & { close: () => void; created: () => void },
) {
  const formId = createUniqueId();
  const [saving, setSaving] = createSignal(false);
  const [name, setName] = createSignal("");
  const [customSlug, setCustomSlug] = createSignal<string>();
  const [domain, setDomain] = createSignal("");
  const [submitted, setSubmitted] = createSignal(false);
  const project = () => props.kind === "project";
  const slug = () => customSlug() ?? suggestSlug(name());
  const minSlug = () => (project() ? 3 : 2);
  const nameError = () =>
    submitted() && name().trim().length < 3
      ? "Enter at least 3 characters."
      : undefined;
  const slugError = () =>
    submitted() && !project() && !handlePattern.test(slug().trim())
      ? handleHelp
      : submitted() && slug().trim().length < minSlug()
        ? "Enter at least " + minSlug() + " characters."
        : undefined;

  async function submit() {
    if (saving()) return;
    setSubmitted(true);
    const title = name().trim();
    const identifier = slug().trim();
    if (title.length < 3 || identifier.length < minSlug()) return;
    setSaving(true);
    try {
      if (project()) {
        const body = {
          name: title,
          brand_slug: identifier,
          ...(domain().trim() ? { domain: domain().trim() } : {}),
        };
        const result = await createProject({
          ...body,
          ...(props.organizationId
            ? { organization_id: props.organizationId }
            : {}),
        });
        if (result.status === 201 && result.data) {
          const created = result.data;
          appQueryClient.setQueryData<Project[]>(projectKeys.lists(), (prev) =>
            prev ? [...prev, created] : [created],
          );
          if (props.organizationId) {
            appQueryClient.setQueryData<Project[]>(
              organizationKeys.projects(props.organizationId),
              (prev) => (prev ? [...prev, created] : [created]),
            );
          }
        } else {
          props.created();
        }
      } else {
        if (!(await checkHandle(identifier))) return;
        const result = await createOrganization({
          name: title,
          slug: identifier,
        });
        if (result.status === 201 && result.data) {
          const created = { ...result.data, role: "owner" as const };
          appQueryClient.setQueryData<MyOrganization[]>(
            organizationKeys.lists(),
            (prev) => (prev ? [...prev, created] : [created]),
          );
        } else {
          props.created();
        }
      }
      toast.success(project() ? "Project created." : "Organization created.");
      props.close();
    } catch (err) {
      const status = httpStatus(err);
      const message =
        httpMessage(err) ??
        (status === 403
          ? "You don’t have permission to create this " + props.kind + "."
          : status === 409
            ? "These details are already in use. Check the slug and domain."
            : status === 400
              ? "Check the fields and try again."
              : "Could not create this " + props.kind + ". Please try again.");
      toast.error(message);
    } finally {
      setSaving(false);
    }
  }
  const control = {
    variant: "filled",
    shape: "soft",
    inputClass: "border-border focus:border-accent/70",
  } as const;
  return (
    <Dialog
      open
      class="font-body sm:max-w-115"
      title={
        <span class="flex items-center gap-3 font-heading text-xl tracking-tight">
          <span class="grid size-9 place-items-center rounded-lg border border-accent/20 bg-accent/10 text-accent">
            {project() ? (
              <Layers class="size-5" />
            ) : (
              <Building class="size-5" />
            )}
          </span>
          New {props.kind}
        </span>
      }
      description={
        project()
          ? props.organizationId
            ? "Add a project to this organization."
            : "Create a standalone project for your app."
          : "Group projects and manage team access in one place."
      }
      preventClose={saving()}
      onOpenChange={(open) => {
        if (!open && !saving()) props.close();
      }}
      footer={
        <>
          <Button variant="ghost" disabled={saving()} onClick={props.close}>
            Cancel
          </Button>
          <Button type="submit" form={formId} disabled={saving()}>
            {saving() ? "Creating…" : "Create " + props.kind}
          </Button>
        </>
      }
    >
      <form
        id={formId}
        novalidate
        class="space-y-5 text-sm"
        onSubmit={(e) => {
          e.preventDefault();
          void submit();
        }}
      >
        <InputLabel
          {...control}
          name="name"
          label="Name"
          required
          disabled={saving()}
          value={name()}
          error={nameError()}
          onInput={(e) => setName(e.currentTarget.value)}
        />
        <InputLabel
          {...control}
          name="slug"
          label={project() ? "Slug" : "Handle"}
          required
          autocomplete="off"
          disabled={saving()}
          maxlength={project() ? 32 : undefined}
          value={slug()}
          error={slugError()}
          hint="Suggested from the name. You can edit it here."
          onInput={(e) => setCustomSlug(e.currentTarget.value)}
        />
        <Show when={project()}>
          <InputLabel
            {...control}
            name="domain"
            label="Domain (optional)"
            hint="You can verify ownership later."
            disabled={saving()}
            value={domain()}
            onInput={(e) => setDomain(e.currentTarget.value)}
            endAdornment={
              <Globe
                class="mx-3 size-4 text-muted-foreground"
                aria-hidden="true"
              />
            }
          />
        </Show>
      </form>
    </Dialog>
  );
}
