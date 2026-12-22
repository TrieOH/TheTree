import { Link, linkOptions } from "@tanstack/solid-router";
import { Show } from "solid-js";
import ArrowLeft from "~icons/lucide/arrow-left";
import { Mark } from "@/features/home/Brand";
import { ThemeToggle } from "@/shared/ui/ThemeToggle";

export function PageHeader(props: {
  workspace?: boolean;
  organizationId?: string;
}) {
  function destination() {
    const organizationID = props.organizationId;
    return organizationID
      ? linkOptions({
          to: "/admin/$organizationID",
          params: { organizationID },
        })
      : linkOptions({ to: "/admin/projects" });
  }
  return (
    <header class="border-b border-border bg-card/60">
      <div class="mx-auto flex h-16 max-w-5xl items-center gap-1.5 sm:gap-3 px-4 sm:px-7">
        <Link
          to="/"
          class="flex items-center gap-2 font-heading text-lg font-semibold tracking-tight"
        >
          <Mark class="w-6" />
          IdentityX
        </Link>
        <div class="ml-auto flex items-center gap-1.5 sm:gap-3">
          <Show when={props.workspace}>
            <Link
              {...destination()}
              class="group inline-flex h-10 items-center gap-2 rounded-xl border border-border bg-card pl-1.5 pr-3 text-sm font-medium shadow-sm transition-colors hover:border-accent/50 hover:bg-accent/5 focus-visible:ring-2 focus-visible:ring-accent"
            >
              <span class="grid size-7 place-items-center rounded-lg bg-accent/10 text-accent">
                <ArrowLeft class="size-4 motion-safe:transition-transform group-hover:-translate-x-0.5" />
              </span>
              Workspace
            </Link>
          </Show>
          <ThemeToggle label="Toggle theme" />
        </div>
      </div>
    </header>
  );
}
