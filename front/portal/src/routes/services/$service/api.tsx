import { Drawer, cn } from "@trieoh/ui-solid";
import { Link, createFileRoute, notFound, useLocation } from "@tanstack/solid-router";
import { For, Show, createEffect, createMemo, createSignal, onSettled, untrack } from "solid-js";
import BoxIcon from "~icons/lucide/box";
import ChevronDownIcon from "~icons/lucide/chevron-down";
import ChevronIcon from "~icons/lucide/chevron-right";
import { findService } from "@/features/catalog/services";
import { createFilter } from "@/features/api-reference/filter";
import { loadApi, openModel, operationAnchor, schemaAnchor, tagAnchor, type ApiModel, type ApiOperation } from "@/features/api-reference/model";
import { ApiNav } from "@/features/api-reference/ui/ApiNav";
import { Fold } from "@/features/api-reference/ui/Fold";
import { METHOD_TEXT } from "@/features/api-reference/ui/MethodBadge";
import { OperationSection } from "@/features/api-reference/ui/OperationSection";
import { SchemaView } from "@/features/api-reference/ui/SchemaView";

export const Route = createFileRoute("/services/$service/api")({
  loader: async ({ params }) => {
    const service = findService(params.service);
    if (!service) throw notFound();
    return { service, api: await loadApi(service.id) };
  },
  head: ({ loaderData }) => ({ meta: [{ title: `${loaderData?.service.name ?? ""} API · TrieOH dev` }] }),
  component: ApiPage,
});

function ApiPage() {
  const data = Route.useLoaderData();
  return (
    <Show
      when={data().api}
      fallback={
        <p class="mx-auto max-w-[760px] py-8 text-[13px] text-muted-foreground">
          This build has no generated spec for {data().service.name}. Run <code>just gen</code>.
        </p>
      }
    >
      {(api) => <Reference api={api()} />}
    </Show>
  );
}

const reduceMotion = () => window.matchMedia("(prefers-reduced-motion: reduce)").matches;
const toggled = (set: ReadonlySet<string>, key: string, on = !set.has(key)) => {
  const next = new Set(set);
  if (on) next.add(key);
  else next.delete(key);
  return next;
};

function Reference(props: { api: ApiModel }) {
  const data = Route.useLoaderData();
  const location = useLocation();
  const filter = createFilter();
  const operations = createMemo(() => props.api.tags.flatMap((tag) => tag.operations));
  const [openOps, setOpenOps] = createSignal<ReadonlySet<string>>(new Set(), { name: "api-open-ops" });
  const [shutTags, setShutTags] = createSignal<ReadonlySet<string>>(new Set(), { name: "api-shut-tags" });
  const [active, setActive] = createSignal<string | null>(null, { name: "api-active" });
  const [sheet, setSheet] = createSignal(false, { name: "api-sheet" });
  const activeOp = () => operations().find((op) => op.id === active()) ?? null;
  const tagOf = (id: string) => props.api.tags.find((tag) => tag.operations.some((op) => op.id === id))?.name ?? null;
  const shownIn = (ops: readonly ApiOperation[]) => ops.filter(filter.matches).length;

  // The list follows the reading: the group being read is open and the others
  // closed, until the reader opens or closes groups themselves; that choice
  // lasts until the reading moves into another group.
  const readingTag = createMemo(() => (active() ? tagOf(active()!) : null), { name: "api-reading-tag" });
  const [groupChoice, setGroupChoice] = createSignal<{ at: string | null; open: ReadonlySet<string> } | null>(null, {
    name: "api-group-choice",
  });
  const openGroups = createMemo<ReadonlySet<string>>(
    () => {
      const choice = groupChoice();
      const at = readingTag();
      if (choice && choice.at === at) return choice.open;
      return at ? new Set([at]) : new Set();
    },
    { name: "api-open-groups" },
  );
  const toggleGroup = (tag: string) => setGroupChoice({ at: readingTag(), open: toggled(openGroups(), tag) });

  let rail: HTMLElement | undefined;

  // Which endpoint is being read: the last visible one whose top has passed
  // a line 30% down the screen. Read on scroll, once a frame.
  onSettled(() => {
    let frame = 0;
    const update = () => {
      frame = 0;
      const line = window.innerHeight * 0.3;
      let current: string | null = null;
      for (const element of document.querySelectorAll<HTMLElement>("[data-operation]")) {
        if (element.closest("[inert]")) continue;
        if (element.getBoundingClientRect().top > line) break;
        current = element.dataset.operation ?? null;
      }
      setActive(current);
    };
    const onScroll = () => {
      if (!frame) frame = requestAnimationFrame(update);
    };
    // "/" jumps to the filter.
    const onKey = (event: KeyboardEvent) => {
      if (event.key !== "/" || (event.target as Element).closest?.("input,textarea")) return;
      const input = document.querySelector<HTMLInputElement>('[data-api-filter="primary"]');
      if (input?.offsetParent) {
        event.preventDefault();
        input.focus();
      }
    };
    update();
    window.addEventListener("scroll", onScroll, { passive: true });
    document.addEventListener("keydown", onKey);
    return () => {
      window.removeEventListener("scroll", onScroll);
      document.removeEventListener("keydown", onKey);
      cancelAnimationFrame(frame);
    };
  });

  // The endpoint being read stays in view in the rail's own scroll, once its
  // group has finished opening.
  createEffect(
    () => active(),
    (id) => {
      if (!id) return;
      setTimeout(() => {
        const scroller = rail?.querySelector<HTMLElement>("[data-api-nav-scroll]");
        const link = scroller?.querySelector<HTMLElement>(`[data-nav-op="${CSS.escape(id)}"]`);
        if (!scroller || !link || link.closest("[inert]")) return;
        const r = link.getBoundingClientRect();
        const s = scroller.getBoundingClientRect();
        if (r.top < s.top + 40 || r.bottom > s.bottom - 40) {
          scroller.scrollTo({
            top: scroller.scrollTop + r.top - s.top - scroller.clientHeight / 2,
            behavior: reduceMotion() ? "auto" : "smooth",
          });
        }
      }, 300);
    },
  );

  const setOp = (id: string, open: boolean) => setOpenOps((set) => toggled(set, id, open));
  const goTo = (op: ApiOperation) => {
    setSheet(false);
    const tag = tagOf(op.id);
    if (tag && shutTags().has(tag)) setShutTags((set) => toggled(set, tag, false));
    setOp(op.id, true);
    requestAnimationFrame(() =>
      document
        .getElementById(operationAnchor(op))
        ?.scrollIntoView({ behavior: reduceMotion() ? "auto" : "smooth", block: "start" }),
    );
  };
  // A link to one endpoint or schema opens it, wherever it came from.
  createEffect(
    () => {
      const hash = location().hash;
      return {
        hash,
        op: operations().find((candidate) => operationAnchor(candidate) === hash),
        model: Object.keys(props.api.schemas).find((name) => schemaAnchor(name) === hash),
      };
    },
    ({ hash, op, model }) => {
      if (op) untrack(() => goTo(op));
      if (!model) return;
      openModel(model);
      requestAnimationFrame(() => document.getElementById(hash)?.scrollIntoView({ block: "start" }));
    },
  );
  const all = (open: boolean) => {
    if (open) setShutTags(new Set<string>());
    setOpenOps((set) => {
      const next = new Set(set);
      for (const op of operations()) {
        if (!filter.matches(op)) continue;
        if (open) next.add(op.id);
        else next.delete(op.id);
      }
      return next;
    });
  };

  const nav = (primary: boolean) => (
    <ApiNav
      api={props.api}
      filter={filter}
      active={active()}
      openGroups={openGroups()}
      onGroup={toggleGroup}
      onGo={goTo}
      onAnchor={() => setSheet(false)}
      primary={primary}
    />
  );

  return (
    <div class="grid lg:grid-cols-[minmax(0,1fr)_260px] xl:grid-cols-[minmax(0,1fr)_280px]">
      <div class="min-w-0 pb-36 lg:px-8 lg:pt-8">
        {/* Phones and tablets: a bar that says where you are and opens the list. */}
        <button
          type="button"
          aria-haspopup="dialog"
          onClick={() => setSheet(true)}
          class="sticky top-14 z-20 -mx-4 -mt-6 mb-4 flex h-11 w-[calc(100%+2rem)] items-center gap-2 border-b border-border bg-background/[0.92] px-4 text-left text-[13px] backdrop-blur lg:hidden"
        >
          <span class="whitespace-nowrap text-muted-foreground">{(active() && tagOf(active()!)) || "Endpoints"}</span>
          <span class="flex min-w-0 flex-1 items-center gap-1.5 overflow-hidden whitespace-nowrap">
            <Show
              when={activeOp()}
              fallback={<span class="text-muted-foreground">{operations().length} endpoints</span>}
            >
              {(op) => (
                <>
                  <b class={cn("font-mono text-[10px] font-semibold uppercase", METHOD_TEXT[op().method])}>{op().method}</b>
                  <span class="truncate">{op().summary}</span>
                </>
              )}
            </Show>
          </span>
          <Show when={filter.filtering()}>
            <span class="rounded-full bg-accent px-[5px] font-mono text-[10px] font-semibold leading-4 text-accent-foreground">
              {shownIn(operations())}
            </span>
          </Show>
          <ChevronDownIcon class="size-3.5 text-muted-foreground" />
        </button>

        <div class="mx-auto flex w-full max-w-[860px] flex-col gap-9">
          <header>
            <nav class="flex items-center gap-2 text-[13px] text-muted-foreground">
              <Link to="/services/$service" params={{ service: data().service.id }} class="hover:text-foreground">
                {data().service.name}
              </Link>
              <span>/</span>
              <span class="text-foreground">API reference</span>
            </nav>
            <h1 class="mt-2.5 font-heading text-[28px] font-semibold leading-tight tracking-tight">{props.api.title}</h1>
            <p class="mt-2.5 font-mono text-[12px] text-muted-foreground">
              v{props.api.version} · base URL {props.api.baseUrl}
            </p>
            <details class="mt-3 rounded-xl border border-border px-4 py-3">
              <summary class="cursor-pointer text-[13px] font-medium">Overview and authentication</summary>
              <div class="prose-doc prose-wide mt-3 text-[13.5px]" innerHTML={props.api.description} />
              <ul class="mt-3 space-y-1 text-[13px]">
                <For each={props.api.auth}>
                  {(auth) => (
                    <li>
                      <code class="font-mono">{auth.name}</code>
                      <span class="text-muted-foreground">: {auth.summary}</span>
                    </li>
                  )}
                </For>
              </ul>
              <p class="mt-3 text-[13px] text-muted-foreground">
                Every endpoint can also answer <code class="font-mono text-foreground">500 internal-server-error</code>, so
                it isn't listed under each one.
              </p>
            </details>
            <div class="mt-4 flex items-center gap-3">
              <For each={[["Open all endpoints", true], ["Close all", false]] as const}>
                {([text, open]) => (
                  <button
                    type="button"
                    onClick={() => all(open)}
                    class="h-7 rounded-md border border-border px-2.5 text-[12.5px] font-medium hover:bg-foreground/5"
                  >
                    {text}
                  </button>
                )}
              </For>
            </div>
          </header>

          <div class="flex flex-col">
            <For each={props.api.tags}>
              {(tag, index) => {
                const shown = () => shownIn(tag.operations);
                const open = () => !shutTags().has(tag.name);
                // A rule between visible groups, not above the first.
                const first = () => !props.api.tags.slice(0, index()).some((t) => shownIn(t.operations) > 0);
                return (
                  <Fold open={shown() > 0}>
                    <section
                      id={tagAnchor(tag.name)}
                      class={cn("flex scroll-mt-[calc(var(--shell)+1rem)] flex-col gap-0.5 pb-3.5 max-lg:scroll-mt-[108px]", !first() && "border-t border-border pt-3.5")}
                    >
                      <h2>
                        <button
                          type="button"
                          aria-expanded={open() ? "true" : "false"}
                          onClick={() => setShutTags((set) => toggled(set, tag.name))}
                          class="-ml-1 flex w-full items-center gap-2 rounded-lg py-1 pl-0.5 pr-1.5 text-left font-heading text-[20px] font-semibold hover:bg-foreground/5"
                        >
                          <ChevronIcon
                            class={cn("size-[18px] text-muted-foreground transition-transform duration-200", open() && "rotate-90")}
                          />
                          {tag.name}
                          <span class="ml-1 font-mono text-[12px] font-normal text-muted-foreground">
                            {filter.filtering() ? `${shown()} of ${tag.operations.length}` : tag.operations.length}
                          </span>
                        </button>
                      </h2>
                      <Show when={tag.description}>
                        <div
                          class="prose-doc prose-wide ml-[22px] text-[13.5px] text-muted-foreground"
                          innerHTML={tag.description}
                        />
                      </Show>
                      <Fold open={open()}>
                        <div class="pb-[22px] pt-2">
                          <For each={tag.operations}>
                            {(op) => (
                              <Fold open={filter.matches(op)}>
                                <OperationSection
                                  op={op}
                                  service={data().service.id}
                                  api={props.api}
                                  open={openOps().has(op.id)}
                                  active={active() === op.id}
                                  query={filter.q()}
                                  onToggle={() => setOp(op.id, !openOps().has(op.id))}
                                />
                              </Fold>
                            )}
                          </For>
                        </div>
                      </Fold>
                    </section>
                  </Fold>
                );
              }}
            </For>
          </div>

          <Show when={shownIn(operations()) === 0}>
            <div class="rounded-xl border border-dashed border-border p-7 text-center text-[13.5px] text-muted-foreground">
              No endpoint matches the filter.{" "}
              <button type="button" onClick={filter.clear} class="font-medium text-accent">
                Clear filters
              </button>
            </div>
          </Show>

          <section id="models" class="flex scroll-mt-[calc(var(--shell)+1rem)] flex-col gap-2 max-lg:scroll-mt-[108px]">
            <h2 class="mb-1 font-heading text-[20px] font-semibold">Models</h2>
            <For each={Object.entries(props.api.schemas)}>
              {([name, node]) => (
                <details id={schemaAnchor(name)} class="scroll-mt-[calc(var(--shell)+1rem)] rounded-xl border border-border max-lg:scroll-mt-[108px]">
                  <summary class="flex cursor-pointer items-center gap-2 px-3 py-2.5 font-mono text-[13px] font-medium hover:bg-foreground/5">
                    <BoxIcon aria-hidden="true" class="size-3.5 shrink-0 text-accent" />
                    {name}
                    <Show when={!("ref" in node) && node.properties}>
                      <span class="ml-auto font-body text-[12px] font-normal text-muted-foreground">
                        {Object.keys((!("ref" in node) && node.properties) || {}).length} fields
                      </span>
                    </Show>
                  </summary>
                  <div class="border-t border-border p-3">
                    <SchemaView node={node} />
                  </div>
                </details>
              )}
            </For>
          </section>
        </div>
      </div>

      <aside
        ref={(element) => (rail = element)}
        aria-label="Endpoints"
        class="sticky top-(--shell) hidden h-[calc(100dvh-var(--shell))] flex-col self-start border-l border-border px-3.5 pb-4 pt-6 lg:flex"
      >
        {nav(true)}
      </aside>

      <Drawer
        side="bottom"
        open={sheet()}
        onClose={() => setSheet(false)}
        title="Endpoints"
        class="flex h-[82dvh] flex-col bg-popover px-3.5 pb-[calc(14px+env(safe-area-inset-bottom))] pt-2 lg:hidden"
      >
        <div class="mx-auto mb-2.5 mt-0.5 h-1 w-10 rounded-full bg-border" />
        {nav(false)}
      </Drawer>
    </div>
  );
}
