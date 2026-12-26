import { useQuery } from "@trieoh/front-core-solid";
import { createProjectAuditLogFetcher } from "@/features/audit/api";
import { AuditLogSection } from "@/features/audit/ui/AuditLogSection";
import { ProjectBansSection } from "./ProjectBansSection";
import { useAuth } from "@trieoh/identityx-sdk-ts-solid";
import { Skeleton } from "@trieoh/ui-solid";
import { createSignal, Show, untrack } from "solid-js";
import Ban from "~icons/lucide/ban";
import History from "~icons/lucide/history";
import ShieldCheck from "~icons/lucide/shield-check";
import SlidersHorizontal from "~icons/lucide/sliders-horizontal";
import { LoadError } from "@/features/admin/shell/LoadError";
import { SectionTabs } from "@/features/admin/shell/SectionTabs";
import {
  projectKeys,
  projectQueryOptions,
  projectVerificationQueryOptions,
} from "../api";
import { ProjectGeneralSettings } from "./ProjectGeneralSettings";
import { ProjectVerificationSection } from "./ProjectVerificationSection";
import type { SettingsTab } from "../model/settings";

export function ProjectSettingsPage(props: {
  projectId: string;
  initialTab?: SettingsTab;
  /** Already chosen in the ban form. */
  banUser?: string;
}) {
  const { auth } = useAuth();
  const initial = untrack(() => props.initialTab ?? "general");
  const [tab, setTab] = createSignal<SettingsTab>(initial);
  const [visited, setVisited] = createSignal(new Set<SettingsTab>([initial]));
  function openTab(next: SettingsTab) {
    setTab(next);
    setVisited((tabs) => tabs.has(next) ? tabs : new Set(tabs).add(next));
  }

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
                onChange={openTab}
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

            {/* Mount each form on first visit and keep unsaved input across tabs. */}
            <Show when={visited().has("general")}>
              <div class={tab() === "general" ? "flex flex-col gap-5" : "hidden"}>
                <ProjectGeneralSettings project={p()} isOwner={isOwner()} />
              </div>
            </Show>

            <Show when={visited().has("verification")}>
              <div class={tab() === "verification" ? undefined : "hidden"}>
                <ProjectVerificationSection
                  project={p()}
                  isOwner={isOwner()}
                  verification={verification}
                />
              </div>
            </Show>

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
