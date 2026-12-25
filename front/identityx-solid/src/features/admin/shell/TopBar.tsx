import { Link, useLocation } from "@tanstack/solid-router";
import { useAuth } from "@trieoh/identityx-sdk-ts-solid";
import type { Project } from "@trieoh/identityx-api/schemas";
import { Button, cn, Skeleton } from "@trieoh/ui-solid";
import { Show } from "solid-js";
import Menu from "~icons/lucide/menu";
import ScanSearch from "~icons/lucide/scan-search";
import { Mark } from "@/features/home/Brand";
import { workspaceLink } from "@/shared/lib/workspace-search";
import { ThemeToggle } from "@/shared/ui/ThemeToggle";
import { Account } from "./Account";
import { Inbox } from "./Inbox";
import { ProjectSwitcher } from "./ProjectSwitcher";

/**
 * The bar at the top of every page but the home, sign-in and one-step screens.
 * Only the name of what is open changes from page to page: everything else
 * keeps its place, so moving around never shifts it.
 */
export function TopBar(props: {
  /** Workspace the person is in, shown in the account menu. */
  organizationId?: string;
  organization?: string;
  /** Organization "Workspace" goes back to; the personal one when left out. */
  parentId?: string;
  /** What is open, after "Workspace". */
  title?: string;
  /** Holds the title's place while its name loads. */
  loading?: boolean;
  /** The open project, in place of the title. */
  project?: Project;
  projects?: Project[];
  /** Opens the side menu, on screens too narrow to show it. */
  onOpenMenu?: () => void;
}) {
  const { isInitializing, isAuthenticated } = useAuth();
  const location = useLocation();
  const signedOut = () => !isInitializing() && !isAuthenticated();
  const nested = () => Boolean(props.project || props.title || props.loading);
  const parent = () =>
    cn(
      "min-w-0 truncate hover:text-accent pointer-coarse:py-3",
      nested() && "max-sm:hidden",
      // Keeps its width, so the title does not move once the session is known.
      isInitializing() && "invisible",
    );

  return (
    <header class="sticky top-0 z-20 flex h-15 items-center gap-2 border-b border-border bg-card px-3 font-body text-sm font-[550] tracking-[-0.016em] text-foreground sm:gap-3 sm:px-6">
      <Show when={props.onOpenMenu}>
        <Button
          class="size-11 md:hidden"
          variant="ghost"
          size="icon"
          aria-label="Open navigation"
          onClick={() => props.onOpenMenu?.()}
        >
          <Menu class="size-5" />
        </Button>
      </Show>
      <Link
        to="/"
        aria-label="IdentityX home"
        class={cn(
          "grid shrink-0 place-items-center max-md:size-11",
          // The menu button takes this exact place.
          props.onOpenMenu && "max-md:hidden",
        )}
      >
        <Mark class="w-6" />
      </Link>
      <span class="text-muted-foreground max-sm:hidden" aria-hidden="true">
        /
      </span>
      <Show
        when={signedOut()}
        fallback={
          <Link {...workspaceLink(props.parentId)} class={parent()}>
            Workspace
          </Link>
        }
      >
        <Link to="/" class={parent()}>
          IdentityX
        </Link>
      </Show>
      <Show when={nested()}>
        <span class="text-muted-foreground max-sm:hidden" aria-hidden="true">
          /
        </span>
        <Show
          when={props.project}
          fallback={
            <Show
              when={props.title}
              fallback={<Skeleton class="h-4 w-24 shrink" />}
            >
              <span class="truncate">{props.title}</span>
            </Show>
          }
        >
          {(project) => (
            <ProjectSwitcher
              project={project()}
              projects={props.projects ?? []}
            />
          )}
        </Show>
      </Show>
      <Show when={!isInitializing()}>
        <div class="ml-auto flex shrink-0 items-center gap-1 sm:gap-3">
          <Link
            to="/introspect"
            search={{ org: props.organizationId }}
            activeOptions={{ includeSearch: false }}
            aria-label="Introspect"
            title="Introspect a token or API key"
            class={cn(
              "flex h-9 min-w-9 items-center justify-center gap-2 rounded-full font-medium text-muted-foreground transition-colors hover:bg-foreground/5 hover:text-foreground focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-accent aria-[current=page]:text-foreground pointer-coarse:h-11 pointer-coarse:min-w-11 lg:px-3",
              // On a phone the project's name needs this space more.
              props.onOpenMenu && "max-sm:hidden",
            )}
          >
            <ScanSearch class="size-4" aria-hidden="true" />
            <span class="max-lg:hidden">Introspect</span>
          </Link>
          <Show when={isAuthenticated()}>
            <Inbox />
          </Show>
          <ThemeToggle label="Toggle color theme" />
          <Show
            when={isAuthenticated()}
            fallback={
              <Link
                to="/auth"
                search={{ redirect: location().href }}
                class="inline-flex h-10 items-center rounded-full px-3 font-medium transition-colors hover:bg-foreground/5 focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-accent"
              >
                Sign in
              </Link>
            }
          >
            <Account
              organizationId={props.organizationId}
              organization={props.organization}
            />
          </Show>
        </div>
      </Show>
    </header>
  );
}
