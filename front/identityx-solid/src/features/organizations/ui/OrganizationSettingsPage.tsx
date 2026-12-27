import { useQuery } from "@trieoh/front-core-solid";
import type { Organization } from "@trieoh/identityx-api/schemas";
import { Skeleton } from "@trieoh/ui-solid";
import { createSignal, Show } from "solid-js";
import History from "~icons/lucide/history";
import SlidersHorizontal from "~icons/lucide/sliders-horizontal";
import { LoadError } from "@/features/admin/shell/LoadError";
import { SectionTabs } from "@/features/admin/shell/SectionTabs";
import { auditKeys, createOrganizationAuditLogFetcher } from "@/features/audit/api";
import { AuditLogSection } from "@/features/audit/ui/AuditLogSection";
import { organizationsQueryOptions } from "../api";
import { OrganizationSettings } from "./OrganizationSettings";

type SettingsTab = "general" | "activity";

export function OrganizationSettingsPage(props: { org: Organization }) {
  const [tab, setTab] = createSignal<SettingsTab>("general");
  const memberships = useQuery(organizationsQueryOptions);
  const canManage = () => {
    const role = memberships().data?.find((item) => item.id === props.org.id)?.role;
    return role === "admin" || role === "owner";
  };

  return (
    <div class="flex flex-col gap-5 py-2">
      <Show when={memberships().data} fallback={
        <Show when={memberships().isError} fallback={<Skeleton class="h-44 w-full rounded-xl" />}>
          <LoadError
            what="organization permissions"
            error={memberships().error}
            onRetry={() => void memberships().refetch()}
          />
        </Show>
      }>
        <Show when={canManage()} fallback={
          <p class="rounded-xl border border-border bg-card p-5 text-sm text-muted-foreground">
            Only organization administrators and owners can edit settings.
          </p>
        }>
          <SectionTabs<SettingsTab>
            ariaLabel="Organization settings sections"
            value={tab()}
            onChange={setTab}
            items={[
              { id: "general", label: "General", icon: SlidersHorizontal },
              { id: "activity", label: "Audit log", icon: History },
            ]}
          />
          <div hidden={tab() !== "general"}>
            <OrganizationSettings org={props.org} />
          </div>
          <Show when={tab() === "activity" && props.org.id} keyed>
            {(id) => (
              <AuditLogSection
                title="Organization audit log"
                description="Administrative and security events for this organization and all its projects."
                queryKey={auditKeys.organization(id)}
                fetcher={createOrganizationAuditLogFetcher(id)}
              />
            )}
          </Show>
        </Show>
      </Show>
    </div>
  );
}
