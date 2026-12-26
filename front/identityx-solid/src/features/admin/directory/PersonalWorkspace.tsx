import { Link, Outlet, useLocation, useNavigate } from "@tanstack/solid-router";
import { useQuery } from "@trieoh/front-core-solid";
import { useAuth } from "@trieoh/identityx-sdk-ts-solid";
import { Button, Tabs } from "@trieoh/ui-solid";
import { createSignal, Show } from "solid-js";
import Building from "~icons/lucide/building-2";
import Globe from "~icons/lucide/globe";
import Layers from "~icons/lucide/layers";
import Lock from "~icons/lucide/lock";
import Mail from "~icons/lucide/mail";
import Pencil from "~icons/lucide/user-round-pen";
import { useAccountProfile } from "@/features/account/api/profile";
import { EditProfile } from "@/features/admin/shell/EditProfile";
import { profileDisplayLabel } from "@/features/admin/shell/ProfileEditorDialog";
import {
  WorkspaceHeader,
  workspaceTabs,
} from "@/features/admin/shell/WorkspaceHeader";
import { organizationsQueryOptions } from "@/features/organizations/api";
import { profileText } from "@/features/profiles/api/fields";
import { projectsQueryOptions } from "@/features/projects/api";

type TabId = "projects" | "organizations";

/** The signed-in person's own workspace. Each tab is a route of its own. */
export function PersonalWorkspace() {
  const { auth } = useAuth();
  const location = useLocation();
  const navigate = useNavigate();
  const projects = useQuery(() => projectsQueryOptions());
  const organizations = useQuery(() => organizationsQueryOptions());
  const { query } = useAccountProfile();
  const [editing, setEditing] = createSignal(false);

  const profile = () => query().data;
  const displayName = () => profileText(profile()?.profile.display_name);
  const tab = (): TabId =>
    location().pathname.startsWith("/admin/projects")
      ? "projects"
      : "organizations";
  const open = (id: TabId) =>
    void navigate({ to: id === "projects" ? "/admin/projects" : "/admin" });

  return (
    <>
      <Show when={auth.profile()}>
        {(actor) => (
          <WorkspaceHeader
            id={actor().id}
            idLabel="account"
            name={
              displayName() ||
              profileDisplayLabel(profile()) ||
              actor().email ||
              "Personal"
            }
            handle={displayName() ? profile()?.handle : undefined}
            image={profile()?.pfp_url}
            action={
              <Button
                variant="outline"
                aria-label="Edit profile"
                class="bg-card/80 max-sm:size-11 max-sm:px-0"
                onClick={() => setEditing(true)}
              >
                <Pencil class="size-4" aria-hidden="true" />
                <span class="max-sm:hidden">Edit profile</span>
              </Button>
            }
          >
            <Show when={actor().email}>
              {(email) => (
                <span class="inline-flex min-w-0 items-center gap-1.5">
                  <Mail class="size-3.5 shrink-0" aria-hidden="true" />
                  <span class="truncate" title={email()}>
                    {email()}
                  </span>
                </span>
              )}
            </Show>
            <Show when={profile()}>
              {(data) => (
                <Show
                  when={data().visibility === "public" && data().handle}
                  fallback={
                    <span class="inline-flex items-center gap-1.5">
                      <Lock class="size-3.5" aria-hidden="true" />
                      Private profile
                    </span>
                  }
                >
                  {(handle) => (
                    <Link
                      to="/user/$handle"
                      params={{ handle: handle() }}
                      class="touch-target inline-flex items-center gap-1.5 transition-colors hover:text-foreground"
                    >
                      <Globe class="size-3.5" aria-hidden="true" />
                      Public profile
                    </Link>
                  )}
                </Show>
              )}
            </Show>
          </WorkspaceHeader>
        )}
      </Show>
      <Tabs<TabId>
        variant="underline"
        ariaLabel="Personal workspace sections"
        value={tab()}
        onChange={open}
        listClass={workspaceTabs.listClass}
        items={[
          {
            id: "projects",
            label: "Projects",
            icon: Layers,
            count: projects().data?.length,
          },
          {
            id: "organizations",
            label: "Organizations",
            icon: Building,
            count: organizations().data?.length,
          },
        ]}
      />
      <div class={workspaceTabs.panelClass + " pt-5"}>
        <Outlet />
      </div>
      <Show when={editing()}>
        <EditProfile close={() => setEditing(false)} />
      </Show>
    </>
  );
}
