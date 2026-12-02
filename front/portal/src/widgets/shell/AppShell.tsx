import type { JSX } from "@solidjs/web";
import { Link, useLocation } from "@tanstack/solid-router";
import { cn, Drawer } from "@trieoh/ui-solid";
import { For, Show, createContext, createEffect, createSignal, onSettled, useContext } from "solid-js";
import BookIcon from "~icons/lucide/book-open";
import BoxIcon from "~icons/lucide/box";
import ChartIcon from "~icons/lucide/chart-line";
import ChevronIcon from "~icons/lucide/chevron-right";
import ExternalIcon from "~icons/lucide/external-link";
import GitIcon from "~icons/lucide/git-branch";
import HomeIcon from "~icons/lucide/house";
import IssueIcon from "~icons/lucide/circle-dot";
import MenuIcon from "~icons/lucide/menu";
import MoonIcon from "~icons/lucide/moon";
import PanelIcon from "~icons/lucide/panel-left";
import SearchIcon from "~icons/lucide/search";
import SunIcon from "~icons/lucide/sun";
import { REPO_URL, SERVICES } from "@/features/catalog/services";
import { DOC_CATEGORIES } from "@/features/docs/catalog";
import { loadMetrics } from "@/features/metrics/api";
import type { MetricsPayload } from "@/features/metrics/model";
import { useTheme } from "@/shared/lib/theme";
import { StatusDot } from "./StatusDot";

const itemClass =
  "flex h-8 w-full items-center gap-2.5 rounded-lg px-2.5 text-[13.5px] text-muted-foreground transition-colors hover:bg-foreground/5 hover:text-foreground focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring";
const activeClass = "bg-foreground/5 font-medium text-foreground";

function Brand(props: { mini?: boolean }) {
  return (
    <div class="flex items-center gap-2.5">
      <span class="grid size-[22px] shrink-0 place-items-center rounded-md bg-primary">
        <span class="size-2 rounded-[2px] bg-accent" />
      </span>
      <Show when={!props.mini}>
        <b class="font-heading text-[15px] font-semibold">TrieOH</b>
        <small class="text-[13px] text-muted-foreground">dev</small>
      </Show>
    </div>
  );
}

// The folded sidebar: icons only, its labels kept as titles.
const MiniContext = createContext<() => boolean>(() => false);
const useMini = () => useContext(MiniContext);

function NavLink(props: { to: string; icon?: (p: { class?: string }) => JSX.Element; children: JSX.Element; exact?: boolean }) {
  const location = useLocation();
  const mini = useMini();
  const active = () =>
    props.exact ? location().pathname === props.to : location().pathname.startsWith(props.to);
  return (
    <Link
      to={props.to}
      class={cn(itemClass, active() && activeClass, mini() && "[&>span]:sr-only")}
      aria-current={active() ? "page" : undefined}
      title={mini() && typeof props.children === "string" ? props.children : undefined}
    >
      <Show when={props.icon}>{(Icon) => {
        const I = Icon();
        return <I class="size-4 shrink-0" />;
      }}</Show>
      <span>{props.children}</span>
    </Link>
  );
}

function NavGroup(props: {
  label: string;
  icon: (p: { class?: string }) => JSX.Element;
  prefix: string;
  children: JSX.Element;
}) {
  const location = useLocation();
  const mini = useMini();
  const [open, setOpen] = createSignal(false, { name: "nav-group" });
  // Opens itself when the current page is inside the group.
  createEffect(
    () => location().pathname.startsWith(props.prefix),
    (inside) => {
      if (inside) setOpen(true);
    },
  );
  return (
    <div>
      <button
        type="button"
        class={itemClass}
        aria-expanded={open() ? "true" : "false"}
        title={mini() ? props.label : undefined}
        onClick={() => setOpen(!open())}
      >
        <props.icon class="size-4 shrink-0" />
        <Show when={!mini()}>
          {props.label}
          <ChevronIcon class={cn("ml-auto size-3.5 transition-transform", open() && "rotate-90")} />
        </Show>
      </button>
      <Show when={open() && !mini()}>
        <div class="my-0.5 ml-[18px] grid border-l border-border pl-2.5">{props.children}</div>
      </Show>
    </div>
  );
}

function ExternalLink(props: { href: string; label: string; team?: boolean }) {
  const mini = useMini();
  return (
    <Show when={!mini()}>
    <a class={itemClass} href={props.href} target="_blank" rel="noopener">
      {props.label}
      <Show
        when={props.team}
        fallback={<ExternalIcon aria-hidden="true" class="ml-auto size-3.5" />}
      >
        <span class="ml-auto text-[11px]" title="Needs a team login">team</span>
      </Show>
    </a>
    </Show>
  );
}

function ThemeToggle() {
  const { theme, setTheme } = useTheme();
  const mini = useMini();
  const dark = () => theme() === "dark";
  return (
    <button
      type="button"
      class={itemClass}
      title={mini() ? (dark() ? "Light mode" : "Dark mode") : undefined}
      onClick={() => setTheme(dark() ? "light" : "dark")}
    >
      <Show when={dark()} fallback={<MoonIcon class="size-4 shrink-0" />}>
        <SunIcon class="size-4 shrink-0" />
      </Show>
      <Show when={!mini()}>{dark() ? "Light mode" : "Dark mode"}</Show>
    </button>
  );
}

// The sidebar's status dots; loaded once, after the page is up.
const [metrics, setMetrics] = createSignal<MetricsPayload | null>(null, { name: "sidebar-metrics" });
let metricsRequested = false;

function SidebarContent(props: { onFold?: () => void }) {
  const mini = useMini();
  onSettled(() => {
    // Two sidebars are mounted (desktop and the mobile drawer); fetch once.
    if (metricsRequested) return;
    metricsRequested = true;
    loadMetrics().then(setMetrics, () => {});
  });
  const statusOf = (id: string) => metrics()?.services.find((s) => s.id === id)?.status ?? "unknown";

  return (
    <>
      <div class="px-2 pb-3.5 pt-1">
        <Brand mini={mini()} />
      </div>
      <button
        type="button"
        aria-disabled="true"
        title="Search arrives with the docs index"
        class="mx-0.5 mb-2.5 flex h-8 items-center gap-2 rounded-lg border border-border bg-card px-2.5 text-[13px] text-muted-foreground"
      >
        <SearchIcon class="size-4 shrink-0" />
        <Show when={!mini()}>
          Search
          <kbd class="ml-auto font-mono text-[11px]">⌘K</kbd>
        </Show>
      </button>
      <nav aria-label="Portal" class="grid gap-0.5">
        <NavLink to="/" icon={HomeIcon} exact>Home</NavLink>
        <NavGroup label="Services" icon={BoxIcon} prefix="/services">
          <For each={SERVICES}>
            {(service) => (
              <NavLink to={`/services/${service.id}`}>
                <StatusDot status={statusOf(service.id)} />
                {service.name}
              </NavLink>
            )}
          </For>
        </NavGroup>
        <NavLink to="/issues" icon={IssueIcon}>Issues</NavLink>
        <NavLink to="/delivery" icon={GitIcon}>Delivery</NavLink>
        <NavLink to="/metrics" icon={ChartIcon}>Metrics</NavLink>
        <NavGroup label="Docs" icon={BookIcon} prefix="/docs">
          <For each={DOC_CATEGORIES}>
            {(category) => (
              <>
                <NavLink to={`/docs/${category.id}`}>{category.label}</NavLink>
                {/* Service docs come right after onboarding. */}
                <Show when={category.id === "onboarding"}>
                  <NavLink to="/docs/services">Services</NavLink>
                </Show>
              </>
            )}
          </For>
        </NavGroup>
      </nav>
      <div class="flex-1" />
      <div class="grid gap-0.5 border-t border-border pt-2.5">
        <ExternalLink href="https://linear.app/trieoh" label="Linear" team />
        <ExternalLink href="https://trieoh.grafana.net" label="Grafana" team />
        <ExternalLink href={REPO_URL} label="TheTree" />
        <ExternalLink href="https://components.trieoh.com" label="Components" />
        <Show when={props.onFold}>
          {(fold) => (
            <button type="button" class={itemClass} title={mini() ? "Unfold sidebar" : undefined} onClick={() => fold()()}>
              <PanelIcon class="size-4 shrink-0" />
              <Show when={!mini()}>Fold sidebar</Show>
            </button>
          )}
        </Show>
        <ThemeToggle />
      </div>
    </>
  );
}

export function AppShell(props: { children: JSX.Element }) {
  const location = useLocation();
  const [drawer, setDrawer] = createSignal(false, { name: "drawer" });
  // The API reference lays out its own floating columns.
  const wide = () => /^\/services\/[^/]+\/api\/?$/.test(location().pathname);
  // Dashboards compare across columns and need more room than reading pages.
  const dashboard = () => /^\/(metrics|delivery|services\/[^/]+)\/?$/.test(location().pathname);
  // The API reference folds the sidebar to icons to make room for its
  // endpoint rail; the reader can unfold it for the visit.
  const [unfolded, setUnfolded] = createSignal(false, { name: "sidebar-unfolded" });
  const mini = () => wide() && !unfolded();
  createEffect(
    () => location().pathname,
    () => {
      setDrawer(false);
    },
  );

  return (
    <div class={cn("min-h-dvh lg:grid", mini() ? "lg:grid-cols-[60px_minmax(0,1fr)]" : "lg:grid-cols-[232px_minmax(0,1fr)]")}>
      <aside class="sticky top-0 hidden h-dvh flex-col gap-1 overflow-y-auto border-r border-border px-2.5 py-3.5 lg:flex">
        <MiniContext value={mini}>
          <SidebarContent onFold={wide() ? () => setUnfolded(!unfolded()) : undefined} />
        </MiniContext>
      </aside>

      <div class="sticky top-0 z-30 flex h-14 items-center justify-between border-b border-border bg-background/95 px-4 backdrop-blur lg:hidden">
        <Brand />
        <button
          type="button"
          class="inline-flex h-9 items-center gap-2 rounded-lg px-2.5 text-[13px] text-muted-foreground hover:bg-foreground/5"
          aria-expanded={drawer() ? "true" : "false"}
          onClick={() => setDrawer(true)}
        >
          <MenuIcon class="size-4" />
          Menu
        </button>
      </div>

      <Drawer
        side="left"
        open={drawer()}
        onClose={() => setDrawer(false)}
        title="Menu"
        class="flex flex-col gap-1 bg-background px-2.5 py-3.5 lg:hidden"
      >
        <SidebarContent />
      </Drawer>

      <main id="main-content" class={cn("min-w-0", wide() ? "px-4 py-6 lg:py-0 lg:pl-6 lg:pr-0" : "px-4 py-10 sm:px-8 lg:py-14")}>
        <div class={cn("mx-auto w-full", !wide() && (dashboard() ? "max-w-[1040px]" : "max-w-[760px]"))}>
          {props.children}
        </div>
      </main>
    </div>
  );
}
