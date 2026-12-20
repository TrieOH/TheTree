import { useNavigate } from "@tanstack/solid-router";
import { useQuery } from "@trieoh/front-core-solid";
import {
  deleteProject,
  transferProject,
  updateProject,
} from "@trieoh/identityx-api";
import { useAuth } from "@trieoh/identityx-sdk-ts-solid";
import { Button, Dialog, InputLabel, toast } from "@trieoh/ui-solid";
import { createSignal, Show } from "solid-js";
import ArrowRightLeft from "~icons/lucide/arrow-right-left";
import Trash2 from "~icons/lucide/trash-2";
import { accessInput, AccessSelect } from "@/features/admin/shell/AccessFields";
import { httpMessage } from "@/features/admin/shell/errors";
import { Field, SettingsForm, value } from "@/features/admin/shell/Settings";
import {
  organizationKeys,
  organizationsQueryOptions,
} from "@/features/organizations/api";
import {
  projectKeys,
  projectMembersQueryOptions,
  projectQueryOptions,
} from "@/features/projects/api";
import {
  ImageUploadAvatar,
  type PendingImage,
  resolvePendingImage,
} from "@/features/storage/ui/ImageUploadAvatar";
import { appQueryClient } from "@/shared/lib/query-client";
import { resolveTargetActor } from "../model/resolve-actor";

export function ProjectSettingsPage(props: { projectId: string }) {
  const { auth } = useAuth();
  const navigate = useNavigate();

  const [draftLogo, setDraftLogo] = createSignal<PendingImage>();
  const [target, setTarget] = createSignal("");
  const [targetActor, setTargetActor] = createSignal("");
  const [confirmTransfer, setConfirmTransfer] = createSignal(false);
  const [confirmDelete, setConfirmDelete] = createSignal(false);
  const [busy, setBusy] = createSignal(false);

  const orgs = useQuery(() => organizationsQueryOptions());
  const members = useQuery(() => ({
    ...projectMembersQueryOptions(props.projectId),
    enabled: target() === "other",
  }));
  const query = useQuery(() => projectQueryOptions(props.projectId));

  async function save(data: FormData) {
    const project = query().data;
    if (!project) return;
    const logoUrl = await resolvePendingImage(draftLogo(), project.logo_url);
    const res = await updateProject(project.id, {
      name: value(data, "name"),
      logo_url: logoUrl,
    });
    if (res.status === 200) {
      appQueryClient.setQueryData(projectKeys.detail(project.id), res.data);
    }
    setDraftLogo(undefined);
    void Promise.all([
      appQueryClient.invalidateQueries({ queryKey: projectKeys.lists() }),
      appQueryClient.invalidateQueries({ queryKey: organizationKeys.all }),
    ]);
    toast.success("Project updated.");
  }

  async function runTransfer() {
    const project = query().data;
    const dest = target();
    if (!project || !dest || busy()) return;

    setBusy(true);
    try {
      const actor =
        dest === "personal"
          ? auth.profile()?.id
          : dest === "other"
            ? await resolveTargetActor(targetActor(), members().data)
            : undefined;
      if (dest === "other" && !actor) {
        toast.error(
          "Could not find a user with that @handle, member email, or actor ID.",
        );
        return;
      }

      await transferProject(
        project.id,
        actor ? { target_actor_id: actor } : { target_organization_id: dest },
      );
      await Promise.all([
        appQueryClient.invalidateQueries({ queryKey: projectKeys.all }),
        appQueryClient.invalidateQueries({ queryKey: organizationKeys.all }),
      ]);
      toast.success("Project transferred.");
      setConfirmTransfer(false);
      await navigate(
        actor
          ? { to: "/admin/projects", replace: true }
          : {
              to: "/admin/$organizationID",
              params: { organizationID: dest },
              replace: true,
            },
      );
    } catch (e) {
      toast.error(httpMessage(e) ?? "Could not transfer project.");
    } finally {
      setBusy(false);
    }
  }

  async function runDelete() {
    const project = query().data;
    if (!project || busy()) return;
    setBusy(true);
    try {
      await deleteProject(project.id);
      await Promise.all([
        appQueryClient.invalidateQueries({ queryKey: projectKeys.all }),
        appQueryClient.invalidateQueries({ queryKey: organizationKeys.all }),
      ]);
      toast.success("Project deleted.");
      setConfirmDelete(false);
      await navigate(
        project.organization_id
          ? {
              to: "/admin/$organizationID",
              params: { organizationID: project.organization_id },
              replace: true,
            }
          : { to: "/admin/projects", replace: true },
      );
    } catch (e) {
      toast.error(httpMessage(e) ?? "Could not delete project.");
    } finally {
      setBusy(false);
    }
  }

  return (
    <Show
      when={query().data}
      fallback={
        <p class="text-sm text-muted-foreground">
          {query().isError ? "Project not found or no access." : "Loading…"}
        </p>
      }
    >
      {(p) => {
        const isOwner = () => auth.profile()?.id === p().owner_id;
        const transferOptions = () => [
          ...(p().organization_id
            ? [{ value: "personal", label: "My personal account" }]
            : []),
          { value: "other", label: "Another personal account" },
          ...(orgs()
            .data?.filter(
              (org) => org.role !== "member" && org.id !== p().organization_id,
            )
            .map((org) => ({
              value: org.id,
              label: `${org.name} (@${org.slug})`,
            })) ?? []),
        ];
        const destinationLabel = () => {
          const dest = target();
          if (dest === "personal") return "your personal account";
          if (dest === "other") return targetActor().trim() || "another actor";
          return (
            orgs().data?.find((o) => o.id === dest)?.name ?? "that organization"
          );
        };

        return (
          <div class="flex flex-col gap-5">
            <div>
              <h1 class="font-heading text-xl font-semibold tracking-tight">
                Settings
              </h1>
              <p class="mt-0.5 text-xs text-muted-foreground">
                Manage general details, ownership, and deletion for this
                project.
              </p>
            </div>

            <SettingsForm
              title="General"
              description="Update the project display name and logo."
              onSave={save}
            >
              <ImageUploadAvatar
                name={p().name}
                src={p().logo_url}
                pending={draftLogo()}
                label="Project logo"
                onChange={setDraftLogo}
              />
              <Field name="name" label="Name" required initial={p().name} />
            </SettingsForm>

            <Show when={isOwner()}>
              <div class="overflow-hidden rounded-xl border border-border bg-card text-sm">
                <div class="border-b border-border px-4 py-3 sm:px-5">
                  <h2 class="font-heading text-sm font-semibold tracking-tight">
                    Transfer project
                  </h2>
                  <p class="mt-0.5 text-xs text-muted-foreground">
                    Move this project to another organization or personal
                    account.
                  </p>
                </div>
                <div class="space-y-3.5 p-4 sm:p-5">
                  <AccessSelect
                    caption="Destination"
                    placeholder="Choose destination"
                    aria-label="Transfer destination"
                    searchable={false}
                    value={target()}
                    options={transferOptions()}
                    onChange={setTarget}
                  />
                  <Show when={target() === "other"}>
                    <InputLabel
                      {...accessInput}
                      name="actor"
                      label="Target user (@handle, member email, or actor ID)"
                      placeholder="@username or email@example.com"
                      value={targetActor()}
                      onInput={(e) => setTargetActor(e.currentTarget.value)}
                      required
                    />
                  </Show>
                </div>
                <div class="flex items-center justify-end border-t border-border bg-background/30 px-4 py-3 sm:px-5">
                  <Button
                    type="button"
                    size="sm"
                    variant="outline"
                    disabled={!target() || busy()}
                    onClick={() => setConfirmTransfer(true)}
                  >
                    <ArrowRightLeft class="size-3.5" aria-hidden="true" />
                    Transfer project
                  </Button>
                </div>
              </div>

              <div class="overflow-hidden rounded-xl border border-destructive/30 bg-card text-sm">
                <div class="border-b border-destructive/20 px-4 py-3 sm:px-5">
                  <h2 class="font-heading text-sm font-semibold tracking-tight text-destructive">
                    Danger zone
                  </h2>
                  <p class="mt-0.5 text-xs text-muted-foreground">
                    Permanently delete this project and all of its
                    configuration. This cannot be undone.
                  </p>
                </div>
                <div class="flex items-center justify-end bg-background/30 px-4 py-3 sm:px-5">
                  <Button
                    type="button"
                    size="sm"
                    variant="destructive"
                    disabled={busy()}
                    onClick={() => setConfirmDelete(true)}
                  >
                    <Trash2 class="size-3.5" aria-hidden="true" />
                    Delete project
                  </Button>
                </div>
              </div>
            </Show>

            <Show when={confirmTransfer()}>
              <Dialog
                open
                role="alertdialog"
                onOpenChange={(open) => {
                  if (!open) setConfirmTransfer(false);
                }}
                title={`Transfer "${p().name}"?`}
                description={`Transfer this project to ${destinationLabel()}? You may lose access depending on your role there.`}
                footer={
                  <>
                    <Button
                      type="button"
                      variant="ghost"
                      disabled={busy()}
                      onClick={() => setConfirmTransfer(false)}
                    >
                      Cancel
                    </Button>
                    <Button
                      type="button"
                      variant="destructive"
                      disabled={busy()}
                      onClick={() => void runTransfer()}
                    >
                      {busy() ? "Transferring…" : "Transfer"}
                    </Button>
                  </>
                }
              >
                <p class="text-sm text-muted-foreground">
                  Existing API keys, actors, and settings will move with the
                  project.
                </p>
              </Dialog>
            </Show>

            <Show when={confirmDelete()}>
              <Dialog
                open
                role="alertdialog"
                onOpenChange={(open) => {
                  if (!open) setConfirmDelete(false);
                }}
                title={`Delete "${p().name}"?`}
                description="This permanently deletes the project and cannot be undone."
                footer={
                  <>
                    <Button
                      type="button"
                      variant="ghost"
                      disabled={busy()}
                      onClick={() => setConfirmDelete(false)}
                    >
                      Cancel
                    </Button>
                    <Button
                      type="button"
                      variant="destructive"
                      disabled={busy()}
                      onClick={() => void runDelete()}
                    >
                      {busy() ? "Deleting…" : "Delete project"}
                    </Button>
                  </>
                }
              >
                <p class="text-sm text-muted-foreground">
                  All actors, API keys, and project settings will be removed.
                </p>
              </Dialog>
            </Show>
          </div>
        );
      }}
    </Show>
  );
}
