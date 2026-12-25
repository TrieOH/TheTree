import { Link } from "@tanstack/solid-router";
import { useAuth } from "@trieoh/identityx-sdk-ts-solid";
import { cn } from "@trieoh/ui-solid";
import { Show } from "solid-js";
import ArrowLeft from "~icons/lucide/arrow-left";
import Compass from "~icons/lucide/compass";
import { StatusCard, statusLink } from "./StatusCard";
import { TopBar } from "./TopBar";

/** Takes the place of a page that does not exist, inside whatever surrounds it. */
export function NotFound() {
  const { isInitializing, isAuthenticated } = useAuth();
  // Keeps its place until the session is known, so the card does not jump.
  const link = () => cn(statusLink, isInitializing() && "invisible");
  return (
    // The address is left out: anyone can write a message in a link, and it
    // would read here as if IdentityX had said it.
    <StatusCard
      missing
      icon={<Compass aria-hidden="true" />}
      title="Page not found"
      description="The address may be mistyped, or the page may have moved."
      actions={
        <Show
          when={isInitializing() || isAuthenticated()}
          fallback={
            <Link to="/" class={link()}>
              <ArrowLeft class="size-3.5" aria-hidden="true" />
              Go to home
            </Link>
          }
        >
          <Link to="/admin/projects" class={link()}>
            <ArrowLeft class="size-3.5" aria-hidden="true" />
            Go to workspace
          </Link>
        </Show>
      }
    />
  );
}

/** The same, for an address outside the console: a whole page of its own. */
export function NotFoundPage() {
  return (
    <main
      id="main-content"
      class="ix ix-admin min-h-svh bg-background font-body text-foreground"
    >
      <TopBar />
      <NotFound />
    </main>
  );
}
