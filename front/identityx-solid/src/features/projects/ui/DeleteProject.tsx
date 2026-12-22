import { workspaceLink } from "@/shared/lib/workspace-search";
import { useNavigate } from "@tanstack/solid-router";
import type { Project } from "@trieoh/identityx-api/schemas";
import { createSignal, Show } from "solid-js";
import { httpMessage } from "@/features/admin/shell/errors";
import { Button, Dialog, toast } from "@trieoh/ui-solid";
import Trash2 from "~icons/lucide/trash-2";
import { deleteProject } from "@trieoh/identityx-api";
import { removeProjectFromCaches } from "../api/cache";
import { appQueryClient } from "@/shared/lib/query-client";

export function DeleteProject(props: { project: Project }) {
  const navigate = useNavigate();
  const [confirmDelete, setConfirmDelete] = createSignal(false);
  const [busy, setBusy] = createSignal(false);

  async function runDelete() {
    const project = props.project;
    if (busy()) return;
    setBusy(true);
    try {
      await deleteProject(project.id);
      removeProjectFromCaches(
        appQueryClient,
        project.id,
        project.organization_id,
      );
      toast.success("Project deleted.");
      setConfirmDelete(false);
      const organizationID = project.organization_id;
      await navigate({ ...workspaceLink(organizationID), replace: true });
    } catch (e) {
      toast.error(httpMessage(e) ?? "Could not delete project.");
    } finally {
      setBusy(false);
    }
  }

  return (
    <>
      <div class="overflow-hidden rounded-xl border border-destructive/30 bg-card text-sm">
        <div class="border-b border-destructive/20 px-4 py-3 sm:px-5">
          <h2 class="font-heading text-sm font-semibold tracking-tight text-destructive">
            Danger zone
          </h2>
          <p class="mt-0.5 text-xs text-muted-foreground">
            Permanently delete this project and all of its configuration. This
            cannot be undone.
          </p>
        </div>
        <div class="flex items-center justify-end bg-background/30 px-4 py-3 sm:px-5">
          <Button
            type="button"
            variant="destructive"
            disabled={busy()}
            onClick={() => setConfirmDelete(true)}
          >
            <Trash2 class="size-3.5" aria-hidden="true" />
            Delete project
          </Button>
        </div>
      </div>
      <Show when={confirmDelete()}>
        <Dialog
          open
          role="alertdialog"
          onOpenChange={(open) => {
            if (!open) setConfirmDelete(false);
          }}
          title={`Delete "${props.project.name}"?`}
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
    </>
  );
}
