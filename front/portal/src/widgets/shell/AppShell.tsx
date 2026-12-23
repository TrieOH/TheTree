import { Link, useLocation } from "@tanstack/solid-router";
import { cn } from "@trieoh/ui-solid";
import { Dynamic, type JSX } from "@solidjs/web";
import { For, Show, createEffect, createMemo } from "solid-js";
import BookIcon from "~icons/lucide/book-open";
import BoxesIcon from "~icons/lucide/boxes";
import CircleDotIcon from "~icons/lucide/circle-dot";
import ClockIcon from "~icons/lucide/clock";
import CodeIcon from "~icons/lucide/code-xml";
import ExternalIcon from "~icons/lucide/arrow-up-right";
import MoonIcon from "~icons/lucide/moon";
import RocketIcon from "~icons/lucide/rocket";
import SunIcon from "~icons/lucide/sun";
import { useTheme } from "@/shared/lib/theme";
import { SECTIONS, isExternal, sectionOf, tabsOf, type SectionId, type Tab } from "./nav";

const ICONS: Record<SectionId, (props: { class?: string }) => JSX.Element> = {
  today: ClockIcon,
  services: BoxesIcon,
  api: CodeIcon,
  shipping: RocketIcon,
  issues: CircleDotIcon,
  docs: BookIcon,
};

const focus = "focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-ring";

/** Growth rings: the portal's mark, for a repo called TheTree. */
function Mark() {
  return (
    <svg width="26" height="26" viewBox="0 0 32 32" fill="none" stroke="currentColor" stroke-width="2.6" aria-hidden="true">
      <circle cx="16" cy="16" r="14" />
      <circle cx="14.6" cy="17.4" r="8.6" />
      <circle cx="13.4" cy="18.6" r="3.6" fill="var(--accent)" stroke="none" />
    </svg>
  );
}

function ThemeToggle() {
  const { theme, setTheme } = useTheme();
  const dark = () => theme() === "dark";
  const label = () => (dark() ? "Switch to light" : "Switch to dark");
  return (
    <button
      type="button"
      aria-label={label()}
      title={label()}
      class={cn("grid size-9 shrink-0 place-items-center rounded-lg text-muted-foreground hover:bg-foreground/5 hover:text-foreground", focus)}
      onClick={() => setTheme(dark() ? "light" : "dark")}
    >
      <Show when={dark()} fallback={<MoonIcon class="size-[19px]" />}>
        <SunIcon class="size-[19px]" />
      </Show>
    </button>
  );
}

function TabLink(props: { tab: Tab }) {
  const style = () =>
    cn(
      "flex shrink-0 items-center gap-1 whitespace-nowrap rounded-md px-2.5 py-1.5 text-[14px] font-medium max-lg:px-3 max-lg:py-2",
      focus,
      props.tab.active ? "bg-foreground/[0.07] text-foreground" : "text-muted-foreground hover:text-foreground",
    );
  return (
    <Show
      when={isExternal(props.tab.to)}
      fallback={
        <Link to={props.tab.to as never} activeOptions={{ exact: true }} class={style()} aria-current={props.tab.active ? "page" : undefined}>
          {props.tab.label}
        </Link>
      }
    >
      <a href={props.tab.to} target="_blank" rel="noopener" class={style()}>
        {props.tab.label}
        <ExternalIcon class="size-3.5 opacity-70" aria-hidden="true" />
      </a>
    </Show>
  );
}

/** The section's own header. On a phone it scrolls sideways and keeps the open tab in view. */
function SectionBar(props: { path: string }) {
  const tabs = createMemo(() => tabsOf(props.path), { name: "shell-tabs" });
  let bar: HTMLElement | undefined;
  createEffect(
    () => props.path,
    () => {
      const open = bar?.querySelector<HTMLElement>("[aria-current=page]");
      if (bar && open) bar.scrollLeft = open.offsetLeft - (bar.clientWidth - open.offsetWidth) / 2;
    },
  );
  return (
    <Show when={tabs().start.length > 0}>
      <nav
        ref={(element) => {
          bar = element;
        }}
        aria-label="In this section"
        class="relative flex h-12 items-center gap-1 overflow-x-auto border-b border-border bg-background px-3 [scrollbar-width:none] sm:px-5 lg:sticky lg:top-14 lg:z-20"
      >
        <For each={tabs().start} keyed={(tab) => tab.label}>{(tab) => <TabLink tab={tab()} />}</For>
        <span class="min-w-3 flex-1" />
        <For each={tabs().end} keyed={(tab) => tab.label}>{(tab) => <TabLink tab={tab()} />}</For>
      </nav>
    </Show>
  );
}

export function AppShell(props: { children: JSX.Element }) {
  const location = useLocation();
  const path = () => location().pathname;
  const section = createMemo(() => sectionOf(path()), { name: "shell-section" });
  const api = () => /^\/services\/[^/]+\/api\/?$/.test(path());
  // These lay out their own width and padding, up to the edges.
  const edge = () => /^\/(usage|services(\/[^/]+)?)\/?$/.test(path());
  // Dashboards compare across columns and need more room than reading pages.
  const dashboard = () => /^\/(metrics|delivery)\/?$/.test(path());

  return (
    <div class="min-h-dvh max-lg:pb-[calc(4.25rem+env(safe-area-inset-bottom))]">
      <header class="sticky top-0 z-30 flex h-14 items-center gap-5 border-b border-border bg-background px-4 sm:px-5">
        <Link to="/" class={cn("flex items-center gap-2.5 rounded-md font-heading text-[18px] font-bold tracking-[-0.045em]", focus)}>
          <Mark />
          Portal
        </Link>
        <nav aria-label="Portal" class="flex gap-0.5 max-lg:hidden">
          <For each={SECTIONS}>
            {(item) => (
              <Link
                to={item.to as never}
                aria-current={section() === item.id ? "true" : undefined}
                class={cn(
                  "rounded-md px-2.5 py-1.5 text-[14.5px] font-medium",
                  focus,
                  section() === item.id ? "bg-foreground/[0.07] text-foreground" : "text-muted-foreground hover:text-foreground",
                )}
              >
                {item.label}
              </Link>
            )}
          </For>
        </nav>
        <span class="ml-auto" />
        <ThemeToggle />
      </header>

      <SectionBar path={path()} />

      <main id="main-content" class={cn("min-w-0", edge() ? "" : api() ? "px-4 py-6 lg:p-0" : "px-4 py-8 sm:px-8 lg:py-12")}>
        <div class={cn("mx-auto w-full", !edge() && !api() && (dashboard() ? "max-w-[1040px]" : "max-w-[760px]"))}>
          {props.children}
        </div>
      </main>

      {/* On a phone the sections sit under the thumb. */}
      <nav
        aria-label="Portal"
        class="fixed inset-x-0 bottom-0 z-30 grid grid-cols-6 border-t border-border bg-card px-1 pb-[env(safe-area-inset-bottom)] lg:hidden"
      >
        <For each={SECTIONS}>
          {(item) => (
            <Link
              to={item.to as never}
              aria-current={section() === item.id ? "true" : undefined}
              class={cn(
                "flex h-[68px] flex-col items-center justify-center gap-1 rounded-lg text-[11px] font-medium",
                focus,
                section() === item.id ? "text-foreground [&>svg]:text-accent" : "text-muted-foreground",
              )}
            >
              <Dynamic component={ICONS[item.id]} class="size-[21px]" />
              {item.label}
            </Link>
          )}
        </For>
      </nav>
    </div>
  );
}
