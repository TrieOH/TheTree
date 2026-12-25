import { assertDataResponse } from "@/shared/lib/api-response";
import { useQuery } from "@trieoh/front-core-solid";
import { updateProject } from "@trieoh/identityx-api";
import { createProjectAuditLogFetcher } from "@/features/audit/api";
import { AuditLogSection } from "@/features/audit/ui/AuditLogSection";
import { ProjectBansSection } from "./ProjectBansSection";
import { useAuth } from "@trieoh/identityx-sdk-ts-solid";
import { Checkbox, Skeleton, toast } from "@trieoh/ui-solid";
import { createSignal, Show, untrack } from "solid-js";
import Ban from "~icons/lucide/ban";
import History from "~icons/lucide/history";
import ShieldCheck from "~icons/lucide/shield-check";
import SlidersHorizontal from "~icons/lucide/sliders-horizontal";
import { LoadError } from "@/features/admin/shell/LoadError";
import { SectionTabs } from "@/features/admin/shell/SectionTabs";
import { Field, SettingsForm, value } from "@/features/admin/shell/Settings";
import {
  projectKeys,
  projectQueryOptions,
  projectVerificationQueryOptions,
} from "../api";
import { syncProjectCaches } from "../api/cache";
import { TransferProject } from "./TransferProject";
import { DeleteProject } from "./DeleteProject";
import { ProjectVerificationSection } from "./ProjectVerificationSection";
import {
  ImageUploadAvatar,
  type PendingImage,
  resolvePendingImage,
} from "@/features/storage/ui/ImageUploadAvatar";
import { appQueryClient } from "@/shared/lib/query-client";

export const settingsTabs = [
  "general",
  "verification",
  "bans",
  "activity",
] as const;
type SettingsTab = (typeof settingsTabs)[number];

export function ProjectSettingsPage(props: {
  projectId: string;
  initialTab?: SettingsTab;
  /** Already chosen in the ban form. */
  banUser?: string;
}) {
  const { auth } = useAuth();
  const [tab, setTab] = createSignal<SettingsTab>(
    untrack(() => props.initialTab ?? "general"),
  );
  const [draftLogo, setDraftLogo] = createSignal<PendingImage>();
  const [showOnProfile, setShowOnProfile] = createSignal<boolean>();
  const query = useQuery(() => projectQueryOptions(props.projectId));
  const verification = useQuery(() =>
    projectVerificationQueryOptions(props.projectId),
  );
  /** "4/7" while requirements are missing, nothing once it's verified. */
  const verificationProgress = () => {
    const data = verification().data;
    if (!data || data.verified) return undefined;
    const met = data.requirements.filter((item) => item.met).length;
    return `${met}/${data.requirements.length}`;
  };

  async function save(data: FormData) {
    const project = query().data;
    if (!project) return;
    const logoUrl = await resolvePendingImage(draftLogo(), project.logo_url);
    const supportEmail = value(data, "support_email");
    const description = value(data, "description");
    const isPersonalOwner =
      auth.profile()?.id === project.owner_id && !project.organization_id;
    const res = await updateProject(project.id, {
      name: value(data, "name"),
      logo_url: logoUrl,
      description,
      support_email: supportEmail || null,
      show_on_profile: isPersonalOwner
        ? (showOnProfile() ?? Boolean(project.show_on_profile))
        : undefined,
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
        <Show
          when={query().isError}
          fallback={<Skeleton class="h-44 w-full rounded-xl" />}
        >
          <LoadError
            what="this project"
            error={query().error}
            onRetry={() => void query().refetch()}
          />
        </Show>
      }
    >
      {(p) => {
        const isOwner = () => auth.profile()?.id === p().owner_id;
        return (
          <div class="flex flex-col gap-5">
            <div class="flex flex-wrap items-center justify-between gap-3">
              <div>
                <h1 class="font-heading text-xl font-semibold tracking-tight">
                  Settings
                </h1>
                <p class="mt-0.5 text-xs text-muted-foreground">
                  Manage this project&apos;s details, verification, bans, and
                  ownership.
                </p>
              </div>
              <SectionTabs<SettingsTab>
                ariaLabel="Settings sections"
                value={tab()}
                onChange={setTab}
                items={[
                  { id: "general", label: "General", icon: SlidersHorizontal },
                  {
                    id: "verification",
                    label: "Verification",
                    icon: ShieldCheck,
                    badge: verificationProgress(),
                  },
                  { id: "bans", label: "Bans", icon: Ban },
                  { id: "activity", label: "Audit log", icon: History },
                ]}
              />
            </div>

            {/* Both forms stay mounted so switching tabs keeps what was typed. */}
            <div class={tab() === "general" ? "flex flex-col gap-5" : "hidden"}>
              <SettingsForm
                title="General"
                description="Update the project display name, public description, support email, and logo."
                onSave={save}
              >
                <ImageUploadAvatar
                  name={p().name}
                  src={p().logo_url}
                  pending={draftLogo()}
                  label="Project logo"
                  onChange={setDraftLogo}
                />
                <div class="grid gap-4 sm:grid-cols-2">
                  <Field name="name" label="Name" required initial={p().name} />
                  <Field
                    name="support_email"
                    type="email"
                    label="Support email"
                    initial={p().support_email ?? ""}
                  />
                </div>
                <Field
                  name="description"
                  label="Description"
                  max={500}
                  hint="Shown in public. Up to 500 characters."
                  initial={p().description ?? ""}
                />
                <Show when={isOwner() && !p().organization_id}>
                  <Checkbox
                    class="px-3.5 py-3"
                    label="Show on public profile"
                    description="Display this personal project on your public IdentityX profile."
                    checked={showOnProfile() ?? Boolean(p().show_on_profile)}
                    onChange={setShowOnProfile}
                  />
                </Show>
              </SettingsForm>

              <Show when={isOwner()}>
                <TransferProject project={p()} />
                <DeleteProject project={p()} />
              </Show>
            </div>

            <div class={tab() === "verification" ? undefined : "hidden"}>
              <ProjectVerificationSection project={p()} isOwner={isOwner()} />
            </div>

            <Show when={tab() === "bans"}>
              <ProjectBansSection projectId={p().id} userId={props.banUser} />
            </Show>

            <Show when={tab() === "activity"}>
              <AuditLogSection
                title="Project audit log"
                description="Administrative and security events for this project."
                queryKey={projectKeys.auditLog(p().id)}
                fetcher={createProjectAuditLogFetcher(p().id)}
              />
            </Show>
          </div>
        );
      }}
    </Show>
  );
}
