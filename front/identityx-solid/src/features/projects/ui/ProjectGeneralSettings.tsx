import { createSignal, Show } from "solid-js";
import { Checkbox, toast } from "@trieoh/ui-solid";
import { updateProject } from "@trieoh/identityx-api";
import type { Project } from "@trieoh/identityx-api/schemas";
import { Field, SettingsForm, value } from "@/features/admin/shell/Settings";
import {
  ImageUploadAvatar,
  type PendingImage,
  resolvePendingImage,
} from "@/features/storage/ui/ImageUploadAvatar";
import { assertDataResponse } from "@/shared/lib/api-response";
import { appQueryClient } from "@/shared/lib/query-client";
import { syncProjectCaches } from "../api/cache";
import { TransferProject } from "./TransferProject";
import { DeleteProject } from "./DeleteProject";

export function ProjectGeneralSettings(props: { project: Project; isOwner: boolean }) {
  const [draftLogo, setDraftLogo] = createSignal<PendingImage>();
  const [showOnProfile, setShowOnProfile] = createSignal<boolean>();
  const personalOwner = () => props.isOwner && !props.project.organization_id;
  const visible = () => showOnProfile() ?? Boolean(props.project.show_on_profile);

  async function save(data: FormData) {
    const project = props.project;
    const publish = personalOwner() ? visible() : undefined;
    const logoUrl = await resolvePendingImage(draftLogo(), project.logo_url);
    const supportEmail = value(data, "support_email");
    const description = value(data, "description");
    const res = await updateProject(project.id, {
      name: value(data, "name"),
      logo_url: logoUrl,
      description,
      support_email: supportEmail || undefined,
      show_on_profile: publish,
    });
    assertDataResponse(res);
    syncProjectCaches(appQueryClient, res.data);
    setDraftLogo(undefined);
    toast.success("Project updated.");
  }

  return (
    <>
      <SettingsForm
        title="General"
        description="Update the project display name, public description, support email, and logo."
        onSave={save}
      >
        <ImageUploadAvatar
          name={props.project.name}
          src={props.project.logo_url}
          pending={draftLogo()}
          label="Project logo"
          onChange={setDraftLogo}
        />
        <div class="grid gap-4 sm:grid-cols-2">
          <Field name="name" label="Name" required initial={props.project.name} />
          <Field
            name="support_email"
            type="email"
            label="Support email"
            initial={props.project.support_email ?? ""}
          />
        </div>
        <Field
          name="description"
          label="Description"
          max={500}
          hint="Shown in public. Up to 500 characters."
          initial={props.project.description ?? ""}
        />
        <Show when={personalOwner()}>
          <Checkbox
            class="px-3.5 py-3"
            label="Show on public profile"
            description="Display this personal project on your public IdentityX profile."
            checked={visible()}
            onChange={setShowOnProfile}
          />
        </Show>
      </SettingsForm>

      <Show when={props.isOwner}>
        <TransferProject project={props.project} />
        <DeleteProject project={props.project} />
      </Show>
    </>
  );
}
