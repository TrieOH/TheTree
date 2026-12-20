import { Link } from "@tanstack/solid-router";
import { useQuery, useQueryClient } from "@trieoh/front-core-solid";
import {
  Avatar,
  Button,
  CopyButton,
  Skeleton,
  Tabs,
  toast,
} from "@trieoh/ui-solid";
import { createMemo, createSignal, Show } from "solid-js";
import ArrowLeft from "~icons/lucide/arrow-left";
import Calendar from "~icons/lucide/calendar-days";
import Layers from "~icons/lucide/layers";
import { OrganizationSettings } from "./OrganizationSettings";
import Settings from "~icons/lucide/settings";
import Users from "~icons/lucide/users";
import { Directory } from "@/features/admin/directory/Directory";
import { artwork } from "@/features/profiles/artwork";
import { Contour } from "@/features/admin/directory/DirectoryCard";
import { Members } from "@/features/admin/shell/Members";
import { date } from "@/features/admin/shell/Records";
import { getOrganization } from "@trieoh/identityx-api";
import type { Organization } from "@trieoh/identityx-api/schemas";
import { httpStatus } from "@/features/admin/shell/errors";
import {
  actorProfilesQueryOptions,
  profileDisplayName,
} from "@/features/profiles/api";
import { projectKeys } from "@/features/projects/api";
import {
  organizationKeys,
  organizationMembersQueryOptions,
  organizationProjectsQueryOptions,
  organizationsQueryOptions,
} from "../api";
import { AddMemberDialog } from "./AddMemberDialog";

type TabId = "projects" | "members" | "settings";

export function OrganizationPage(props: { organizationId: string }) {
  const [tab, setTab] = createSignal<TabId>("projects");
  const [addingMember, setAddingMember] = createSignal(false);
  const queryClient = useQueryClient();

  const orgsQuery = useQuery(() => ({
    queryKey: organizationKeys.detail(props.organizationId),
    queryFn: async ({ signal }: { signal: AbortSignal }) => {
      const res = await getOrganization(props.organizationId, { signal });
      if (res.status !== 200) throw res;
      return res.data;
    },
    placeholderData: () =>
      queryClient
        .getQueryData<Organization[]>(organizationsQueryOptions().queryKey)
        ?.find((item) => item.id === props.organizationId),
  }));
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

  const reloadProjects = () => {
    void queryClient.invalidateQueries({
      queryKey: organizationKeys.projects(props.organizationId),
    });
    void queryClient.invalidateQueries({ queryKey: projectKeys.lists() });
  };

  const isLoading = () =>
    (orgsQuery().isPending && !org()) ||
    (projectsQuery().isPending && projectsQuery().data === undefined);

  return (
    <Show
      when={
        httpStatus(orgsQuery().error) !== 404 &&
        httpStatus(projectsQuery().error) !== 404 &&
        (!orgsQuery().isError || org())
      }
      fallback={
        <div role="alert">
          {httpStatus(orgsQuery().error) === 404 ||
            httpStatus(projectsQuery().error) === 404
            ? "Organization not found or no access."
            : "Could not load this organization."}{" "}
          <Button variant="outline" onClick={() => void orgsQuery().refetch()}>
            Try again
          </Button>
        </div>
      }
    >
      <Show
        when={!isLoading()}
        fallback={<Skeleton class="h-44 w-full rounded-xl" />}
      >
        <Show
          when={org()}
          fallback={<div role="alert">Organization unavailable.</div>}
        >
          {(currentOrg) => {
            const pattern = createMemo(() => artwork(currentOrg().id));
            const ownerProfile = () =>
              profilesQuery().data?.[currentOrg().owner_id];
            const ownerName = () => profileDisplayName(ownerProfile());
            return (
              <div class="flex flex-col">
                <section
                  class="ix-org-header relative isolate overflow-hidden bg-card"
                  style={{ "--hue": pattern().hue }}
                >
                  <Contour path={pattern().d} />

                  <div class="mx-auto w-full min-w-0 max-w-350 px-4 sm:px-7 xl:px-10 pt-4">
                    <Link
                      to="/admin"
                      class="inline-flex shrink-0 items-center gap-1.5 text-xs font-medium text-muted-foreground transition-colors hover:text-foreground"
                    >
                      <ArrowLeft class="size-3.5" aria-hidden="true" />
                      All organizations
                    </Link>
                  </div>

                  <div class="mx-auto w-full min-w-0 max-w-350 px-4 sm:px-7 xl:px-10 py-4">
                    <div class="grid min-w-0 grid-cols-[auto_minmax(0,1fr)] items-center gap-x-3 sm:flex sm:gap-4">
                      <Avatar
                        name={currentOrg().name}
                        src={currentOrg().pfp_url || undefined}
                        class="ix-monogram row-span-2 size-12 shrink-0 rounded-xl font-heading text-lg tracking-tight sm:size-14 sm:text-xl"
                      />
                      <div class="contents min-w-0 flex-1 gap-y-1 sm:grid sm:grid-cols-[minmax(0,1fr)_auto] sm:gap-x-4">
                        <div class="flex min-w-0 items-center gap-2.5">
                          <h1 class="truncate font-heading text-2xl font-[610] leading-tight tracking-[-0.04em] sm:text-[28px]">
                            {currentOrg().name}
                          </h1>
                          <span
                            title={currentOrg().slug}
                            class="max-w-[45%] shrink-0 truncate font-mono text-xs text-muted-foreground"
                          >
                            @{currentOrg().slug}
                          </span>
                        </div>

                        <div class="flex flex-wrap items-center gap-x-4 gap-y-1.5 text-xs text-muted-foreground max-sm:col-span-full max-sm:row-start-3 max-sm:mt-3 max-sm:justify-between max-sm:border-t max-sm:border-border max-sm:pt-3">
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
                              <span class="inline-flex items-center gap-1.5">
                                <Avatar
                                  size="sm"
                                  shape="pill"
                                  name={name()}
                                  src={ownerProfile()?.pfp_url || undefined}
                                  class="size-4.5 border-border bg-accent/10 text-[9px] text-accent"
                                />
                                <span>
                                  Owner:{" "}
                                  <strong class="font-medium text-foreground">
                                    {name()}
                                  </strong>
                                </span>
                              </span>
                            )}
                          </Show>
                        </div>
                        <div class="inline-flex min-w-0 items-center gap-1 font-mono text-xs text-muted-foreground col-start-2 max-sm:row-start-2 sm:row-start-1 sm:row-span-2 sm:self-center sm:rounded-md sm:border sm:border-border sm:bg-card/80 sm:py-1 sm:pr-1 sm:pl-3">
                          <span
                            class="max-w-36 truncate"
                            title={currentOrg().id}
                          >
                            ID{" "}
                            {currentOrg().id.length > 14
                              ? currentOrg().id.slice(0, 8) +
                              "…" +
                              currentOrg().id.slice(-4)
                              : currentOrg().id}
                          </span>
                          <CopyButton
                            size="sm"
                            class="size-6"
                            text={currentOrg().id}
                            label="Copy organization ID"
                            copiedLabel="Copied"
                            onCopied={() =>
                              toast.success("Organization ID copied")
                            }
                            onError={() =>
                              toast.error("Could not copy the ID.")
                            }
                          />
                        </div>
                      </div>
                    </div>
                  </div>
                </section>

                <Tabs<TabId>
                  variant="underline"
                  ariaLabel="Organization sections"
                  value={tab()}
                  onChange={setTab}
                  class="gap-5"
                  listClass="bg-card px-4 sm:px-7 xl:px-[max(2.5rem,calc(50%_-_41.25rem))] [&>button]:min-h-11 [&>button]:rounded-t-md [&>button[aria-selected=true]]:bg-accent/8 [&>button:hover]:bg-accent/12 [&>button>span:last-child]:rounded-md max-sm:[&>button]:flex-1 max-sm:[&>button]:justify-center max-sm:[&>button]:gap-1 max-sm:[&>button]:px-1"
                  panelClass="mx-auto w-full min-w-0 max-w-350 px-4 sm:px-7 xl:px-10"
                  items={[
                    {
                      id: "projects",
                      label: "Projects",
                      icon: Layers,
                      count: projectsQuery().data?.length,
                      content: (
                        <Directory
                          kind="project"
                          organizationId={props.organizationId}
                          items={projectsQuery().data ?? []}
                          reload={reloadProjects}
                        />
                      ),
                    },
                    {
                      id: "settings",
                      label: "Settings",
                      icon: Settings,
                      content: <OrganizationSettings org={currentOrg()} />,
                    },
                    {
                      id: "members",
                      label: "Members",
                      icon: Users,
                      count: membersQuery().data?.length,
                      content: (
                        <Show
                          when={!membersQuery().isError || membersQuery().data}
                          fallback={
                            <div
                              role="alert"
                              class="flex items-center gap-3 text-sm"
                            >
                              <span>
                                {httpStatus(membersQuery().error) === 404
                                  ? "Organization not found or no access."
                                  : "Could not load organization members."}
                              </span>
                              <Button
                                variant="outline"
                                size="sm"
                                onClick={() => void membersQuery().refetch()}
                              >
                                Try again
                              </Button>
                            </div>
                          }
                        >
                          <Show
                            when={membersQuery().data !== undefined}
                            fallback={
                              <Skeleton class="h-32 w-full rounded-xl" />
                            }
                          >
                            <Members
                              ownerId={currentOrg().owner_id}
                              organization
                              organizationId={props.organizationId}
                              data={membersQuery().data ?? []}
                              hideHeading
                              onAdd={() => setAddingMember(true)}
                            />
                          </Show>
                        </Show>
                      ),
                    },
                  ]}
                />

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
