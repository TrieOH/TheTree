import { assertDataResponse } from "@/shared/lib/api-response";
import { useQuery } from "@trieoh/front-core-solid";
import { updateProject } from "@trieoh/identityx-api";
import { useAuth } from "@trieoh/identityx-sdk-ts-solid";
import { toast } from "@trieoh/ui-solid";
import { createSignal, Show } from "solid-js";
import { Field, SettingsForm, value } from "@/features/admin/shell/Settings";
import { projectQueryOptions } from "../api";
import { syncProjectCaches } from "../api/cache";
import { TransferProject } from "./TransferProject";
import { DeleteProject } from "./DeleteProject";
import {
  ImageUploadAvatar,
  type PendingImage,
  resolvePendingImage,
} from "@/features/storage/ui/ImageUploadAvatar";
import { appQueryClient } from "@/shared/lib/query-client";
export function ProjectSettingsPage(props: { projectId: string }) {
  const { auth } = useAuth();
  const [draftLogo, setDraftLogo] = createSignal<PendingImage>();
  const query = useQuery(() => projectQueryOptions(props.projectId));

  async function save(data: FormData) {
    const project = query().data;
    if (!project) return;
    const logoUrl = await resolvePendingImage(draftLogo(), project.logo_url);
    const res = await updateProject(project.id, {
      name: value(data, "name"),
      logo_url: logoUrl,
    });
    assertDataResponse(res);
    syncProjectCaches(appQueryClient, res.data);
    setDraftLogo(undefined);
    toast.success("Project updated.");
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
              <TransferProject project={p()} />
              <DeleteProject project={p()} />
            </Show>
          </div>
        );
      }}
    </Show>
  );
}
