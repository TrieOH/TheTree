import { Link, type ErrorComponentProps } from "@tanstack/solid-router";
import { Button } from "@trieoh/ui-solid";
import { createEffect } from "solid-js";
import AlertTriangle from "~icons/lucide/alert-triangle";
import RefreshCw from "~icons/lucide/refresh-cw";
import { StatusCard, statusLink } from "./StatusCard";

/** Takes the place of a page that crashed, so the header around it still works. */
export function RouteError(props: ErrorComponentProps) {
  createEffect(
    () => props.error,
    (error) => console.error("[route-error]", error),
  );
  return (
    <StatusCard
      icon={<AlertTriangle aria-hidden="true" />}
      title="Something went wrong"
      description="This page ran into an unexpected error. Reload it, or go back to your workspace."
      actions={
        <>
          <Link to="/admin/projects" class={statusLink}>
            Go to workspace
          </Link>
          <Button onClick={() => window.location.reload()}>
            <RefreshCw class="size-3.5" aria-hidden="true" />
            Reload page
          </Button>
        </>
      }
    />
  );
}
