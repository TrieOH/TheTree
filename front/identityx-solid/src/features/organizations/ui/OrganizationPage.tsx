import { resolveStorageUrl } from "@trieoh/front-core/storage/url";
import { Panel } from "@/features/admin/shell/Panel";
import { Link } from "@tanstack/solid-router";
import { useQuery } from "@trieoh/front-core-solid";
import {
  Avatar,
  Button,
  Skeleton,
  Tabs,
} from "@trieoh/ui-solid";
import { createSignal, Match, Show, Switch } from "solid-js";
import AlertTriangle from "~icons/lucide/alert-triangle";
import ArrowLeft from "~icons/lucide/arrow-left";
import Calendar from "~icons/lucide/calendar-days";
import FolderLock from "~icons/lucide/folder-lock";
import Layers from "~icons/lucide/layers";
import RefreshCw from "~icons/lucide/refresh-cw";
import { OrganizationSettings } from "./OrganizationSettings";
import Settings from "~icons/lucide/settings";
import Users from "~icons/lucide/users";
import { Directory } from "@/features/admin/directory/Directory";
import { Members } from "@/features/admin/shell/Members";
import { StatusCard, statusLink } from "@/features/admin/shell/StatusCard";
import {
  WorkspaceHeader,
  workspaceTabs,
} from "@/features/admin/shell/WorkspaceHeader";
import { formatShortDate as date } from "@trieoh/shared-utils";
import { httpStatus } from "@/features/admin/shell/errors";
import { LoadError } from "@/features/admin/shell/LoadError";
import {
  actorProfilesQueryOptions,
  profileDisplayName,
} from "@/features/profiles/api";

import {
  organizationMembersQueryOptions,
  organizationProjectsQueryOptions,
  organizationQueryOptions,
} from "../api";
import { AddMemberDialog } from "./AddMemberDialog";

type TabId = "projects" | "members" | "settings";

export function OrganizationPage(props: { organizationId: string }) {
  const [tab, setTab] = createSignal<TabId>("projects");
  const [addingMember, setAddingMember] = createSignal(false);

  const orgsQuery = useQuery(() =>
    organizationQueryOptions(props.organizationId),
  );
  const projectsQuery = useQuery(() =>
    organizationProjectsQueryOptions(props.organizationId),
  );
  const membersQuery = useQuery(() =>
    organizationMembersQueryOptions(props.organizationId),
  );

  const org = () => orgsQuery().data;

  const profilesQuery = useQuery(() => {
    const ownerId = org()?.owner_id;
    return actorProfilesQueryOptions(ownerId ? [ownerId] : []);
  });

  const isLoading = () => orgsQuery().isPending && !org();
  const isMissing = () =>
    httpStatus(orgsQuery().error) === 404 ||
    httpStatus(projectsQuery().error) === 404;

  return (
    <Show
      when={
        !isMissing() && (!orgsQuery().isError || org())
      }
      fallback={
        <StatusCard
          icon={
            <Show
              when={isMissing()}
              fallback={<AlertTriangle aria-hidden="true" />}
            >
              <FolderLock aria-hidden="true" />
            </Show>
          }
          missing={isMissing()}
          title={
            isMissing()
              ? "Organization not found or no access"
              : "Could not load this organization"
          }
          description={
            isMissing()
              ? "It may have been deleted, or you don't have permission to view it."
              : "Something went wrong while loading this organization. Please try again."
          }
          actions={
            <>
              <Link to="/admin" class={statusLink}>
                <ArrowLeft class="size-3.5" aria-hidden="true" />
                All organizations
              </Link>
              <Button
                variant="outline"
                onClick={() => void orgsQuery().refetch()}
              >
                <RefreshCw class="size-3.5" aria-hidden="true" />
                Try again
              </Button>
            </>
          }
        />
      }
    >
      <Show
        when={!isLoading()}
        fallback={
          <div class={workspaceTabs.panelClass + " pt-6"}>
            <Skeleton class="h-44 w-full rounded-xl" />
          </div>
        }
      >
        <Show when={org()}>
          {(currentOrg) => {
            const ownerProfile = () =>
              profilesQuery().data?.[currentOrg().owner_id];
            const ownerName = () => profileDisplayName(ownerProfile());
            return (
              <div class="flex flex-col">
                <WorkspaceHeader
                  id={currentOrg().id}
                  idLabel="organization"
                  name={currentOrg().name}
                  handle={currentOrg().slug}
                  image={currentOrg().pfp_url}
                  back={
                    <Link
                      to="/admin"
                      class="inline-flex shrink-0 items-center gap-1.5 text-xs font-medium text-muted-foreground transition-colors hover:text-foreground pointer-coarse:min-h-9"
                    >
                      <ArrowLeft class="size-3.5" aria-hidden="true" />
                      All organizations
                    </Link>
                  }
                >
                  <Show when={currentOrg().created_at}>
                    {(created) => (
                      <span class="inline-flex items-center gap-1.5">
                        <Calendar class="size-3.5" aria-hidden="true" />
                        Created {date(created())}
                      </span>
                    )}
                  </Show>
                  <Show when={ownerName()}>
                    {(name) => (
                      <span class="inline-flex min-w-0 items-center gap-1.5">
                        <Avatar
                          size="sm"
                          shape="pill"
                          name={name()}
                          src={
                            resolveStorageUrl(ownerProfile()?.pfp_url) ||
                            undefined
                          }
                          class="size-4.5 border-border bg-accent/10 text-[9px] text-accent"
                        />
                        <span class="truncate">
                          Owner:{" "}
                          <strong class="font-medium text-foreground">
                            {name()}
                          </strong>
                        </span>
                      </span>
                    )}
                  </Show>
                </WorkspaceHeader>

                {/* The content stays out of `items`: they are rebuilt whenever a
                    count arrives, and would take the open tab with them. */}
                <Tabs<TabId>
                  variant="underline"
                  ariaLabel="Organization sections"
                  value={tab()}
                  onChange={setTab}
                  listClass={workspaceTabs.listClass}
                  items={[
                    {
                      id: "projects",
                      label: "Projects",
                      icon: Layers,
                      count: projectsQuery().data?.length,
                    },
                    {
                      id: "members",
                      label: "Members",
                      icon: Users,
                      count: membersQuery().data?.length,
                    },
                    { id: "settings", label: "Settings", icon: Settings },
                  ]}
                />
                <div class={workspaceTabs.panelClass + " pt-5"}>
                  <Switch>
                    <Match when={tab() === "projects"}>
                      <Panel query={projectsQuery} what="projects">
                        {(projects) => (
                          <Directory
                            kind="project"
                            organizationId={props.organizationId}
                            items={projects()}
                          />
                        )}
                      </Panel>
                    </Match>
                    <Match when={tab() === "members"}>
                      <Show
                        when={!membersQuery().isError || membersQuery().data}
                        fallback={
                          <LoadError
                            what="members"
                            error={membersQuery().error}
                            onRetry={() => void membersQuery().refetch()}
                          />
                        }
                      >
                        <Show
                          when={membersQuery().data !== undefined}
                          fallback={<Skeleton class="h-32 w-full rounded-xl" />}
                        >
                          <Members
                            ownerId={currentOrg().owner_id}
                            organizationId={props.organizationId}
                            data={membersQuery().data ?? []}
                            hideHeading
                            onAdd={() => setAddingMember(true)}
                          />
                        </Show>
                      </Show>
                    </Match>
                    <Match when={tab() === "settings"}>
                      <OrganizationSettings org={currentOrg()} />
                    </Match>
                  </Switch>
                </div>

                <Show when={addingMember()}>
                  <AddMemberDialog
                    organizationId={props.organizationId}
                    close={() => setAddingMember(false)}
                    added={() => {
                      setAddingMember(false);
                    }}
                  />
                </Show>
              </div>
            );
          }}
        </Show>
      </Show>
    </Show>
  );
}
