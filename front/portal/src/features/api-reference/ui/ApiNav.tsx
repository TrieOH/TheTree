import { cn } from "@trieoh/ui-solid";
import { For, Show, createSignal, onSettled } from "solid-js";
import ChevronIcon from "~icons/lucide/chevron-right";
import FunnelIcon from "~icons/lucide/funnel";
import GlobeIcon from "~icons/lucide/globe";
import LockIcon from "~icons/lucide/lock";
import SearchIcon from "~icons/lucide/search";
import ZapIcon from "~icons/lucide/zap";
import { CHIPS, type ChipKind, type Filter } from "../filter";
import { operationAnchor, tagAnchor, type ApiModel, type ApiOperation } from "../model";
import { Fold } from "./Fold";
import { Highlight } from "./Highlight";
import { METHOD_TEXT } from "./MethodBadge";

const CHIP_ICON: Record<string, (p: { class?: string }) => unknown> = { public: GlobeIcon, token: LockIcon, cached: ZapIcon };

/**
 * The endpoint list: a filter, then tag groups that open to their routes.
 * While filtering, groups open to what matches; otherwise they're open when
 * the reader (or the page, following the reading) opens them.
 */
export function ApiNav(props: {
  api: ApiModel;
  filter: Filter;
  active: string | null;
  openGroups: ReadonlySet<string>;
  onGroup: (tag: string) => void;
  onGo: (op: ApiOperation) => void;
  onAnchor?: () => void;
  /** Where to put the focus for "/". */
  primary?: boolean;
}) {
  const [menu, setMenu] = createSignal(false, { name: "nav-filter-menu" });
  const operations = () => props.api.tags.flatMap((tag) => tag.operations);
  const methods = () => [...new Set(operations().map((op) => op.method))];
  const shownCount = () => operations().filter(props.filter.matches).length;
  let head: HTMLDivElement | undefined;

  onSettled(() => {
    const away = (event: Event) => {
      if (head && !head.contains(event.target as Node)) setMenu(false);
    };
    const key = (event: KeyboardEvent) => {
      if (event.key === "Escape") setMenu(false);
    };
    document.addEventListener("pointerdown", away);
    document.addEventListener("keydown", key);
    return () => {
      document.removeEventListener("pointerdown", away);
      document.removeEventListener("keydown", key);
    };
  });

  const chip = (kind: ChipKind, value: string, text: string, method = false) => {
    const Icon = CHIP_ICON[value] as ((p: { class?: string }) => never) | undefined;
    return (
      <button
        type="button"
        aria-pressed={props.filter.chips()[kind].includes(value) ? "true" : "false"}
        onClick={() => props.filter.toggleChip(kind, value)}
        class={cn(
          "inline-flex h-7 items-center gap-[5px] rounded-full border border-border px-2.5 text-[12px] font-medium text-foreground/80 aria-pressed:border-accent/50 aria-pressed:bg-accent/15 aria-pressed:text-foreground",
          method && cn("font-mono text-[11px] font-semibold uppercase", METHOD_TEXT[value]),
        )}
      >
        {Icon ? <Icon class="size-[13px]" /> : null}
        {text}
      </button>
    );
  };

  return (
    <div class="flex min-h-0 flex-1 flex-col text-[13px]">
      <div ref={(element) => (head = element)} class="relative flex flex-col gap-2 pb-2.5">
        <div class="flex items-baseline justify-between px-1.5 font-heading text-[13px] font-semibold">
          {props.api.title}
          <span class="font-mono text-[11px] font-normal text-muted-foreground">
            {props.filter.filtering() ? `${shownCount()} of ${operations().length}` : `${operations().length} endpoints`}
          </span>
        </div>
        <div class="flex gap-1.5">
          <label class="flex h-[34px] min-w-0 flex-1 items-center gap-1.5 rounded-lg border border-border bg-background px-2 text-muted-foreground focus-within:border-ring max-lg:h-10">
            <SearchIcon class="size-3.5 shrink-0" />
            <input
              type="search"
              placeholder="Filter endpoints"
              aria-label="Filter endpoints"
              data-api-filter={props.primary ? "primary" : ""}
              value={props.filter.query()}
              onInput={(event) => props.filter.setQuery(event.currentTarget.value)}
              onKeyDown={(event) => {
                if (event.key !== "Enter") return;
                const first = operations().find(props.filter.matches);
                if (first) props.onGo(first);
              }}
              class="min-w-0 flex-1 border-0 bg-transparent text-[13px] text-foreground outline-none"
            />
          </label>
          <button
            type="button"
            aria-label="Filters"
            aria-expanded={menu() ? "true" : "false"}
            onClick={() => setMenu(!menu())}
            class={cn(
              "relative grid size-[34px] shrink-0 place-items-center rounded-lg border border-border text-muted-foreground max-lg:size-10",
              (menu() || props.filter.chipCount() > 0) && "border-accent/55 text-foreground",
            )}
          >
            <FunnelIcon class="size-3.5" />
            <Show when={props.filter.chipCount() > 0}>
              <b class="absolute -right-1.5 -top-1.5 h-4 min-w-4 rounded-full bg-accent px-1 text-center font-mono text-[10px] font-semibold leading-4 text-accent-foreground">
                {props.filter.chipCount()}
              </b>
            </Show>
          </button>
        </div>
        <Show when={menu()}>
          <div class="absolute inset-x-0 top-[calc(100%-4px)] z-40 flex flex-col gap-2.5 rounded-xl border border-border bg-popover p-2.5 shadow-[0_20px_40px_-12px] shadow-black/40">
            <For each={CHIPS}>
              {(group) => (
                <div>
                  <h5 class="mb-1.5 text-[11.5px] font-medium text-muted-foreground">{group.title}</h5>
                  <div class="flex flex-wrap gap-1.5">
                    <For each={group.chips}>{(c) => chip(group.kind, c.value, c.label)}</For>
                  </div>
                </div>
              )}
            </For>
            <div>
              <h5 class="mb-1.5 text-[11.5px] font-medium text-muted-foreground">Method</h5>
              <div class="flex flex-wrap gap-1.5">
                <For each={methods()}>{(method) => chip("method", method, method, true)}</For>
              </div>
            </div>
            <Show when={props.filter.chipCount() > 0}>
              <div>{chipButton("Clear filters", props.filter.clear)}</div>
            </Show>
          </div>
        </Show>
      </div>

      <nav aria-label="Endpoints" class="min-h-0 flex-1 overflow-y-auto pr-0.5 [scrollbar-width:thin]" data-api-nav-scroll>
        <For each={props.api.tags}>
          {(tag) => {
            const shown = () => tag.operations.filter(props.filter.matches).length;
            const open = () => (props.filter.filtering() ? shown() > 0 : props.openGroups.has(tag.name));
            const holdsActive = () => tag.operations.some((op) => op.id === props.active);
            return (
              <Fold open={!props.filter.filtering() || shown() > 0}>
                <div class="flex items-center">
                  <button
                    type="button"
                    aria-expanded={open() ? "true" : "false"}
                    aria-label={`Open or close ${tag.name}`}
                    onClick={() => !props.filter.filtering() && props.onGroup(tag.name)}
                    class="grid size-7 shrink-0 place-items-center rounded-md text-muted-foreground max-lg:size-10"
                  >
                    <ChevronIcon class={cn("size-3.5 transition-transform duration-200", open() && "rotate-90")} />
                  </button>
                  <a
                    href={`#${tagAnchor(tag.name)}`}
                    data-nav-tag={tag.name}
                    onClick={() => props.onAnchor?.()}
                    class={cn(
                      "flex h-8 min-w-0 flex-1 items-center justify-between rounded-lg px-1.5 hover:bg-foreground/5 max-lg:h-10",
                      holdsActive() && !open() ? "bg-foreground/[0.09] font-medium text-foreground" : "text-foreground/75",
                    )}
                  >
                    <span>{tag.name}</span>
                    <span class="text-[11px] tabular-nums opacity-70">
                      {props.filter.filtering() ? `${shown()}/` : ""}
                      {tag.operations.length}
                    </span>
                  </a>
                </div>
                <Fold open={open()}>
                  <ul class="mb-1 ml-[13px] border-l border-border pl-1">
                    <For each={tag.operations}>
                      {(op) => (
                        <li>
                          <Fold open={props.filter.matches(op)}>
                            <a
                              href={`#${operationAnchor(op)}`}
                              data-nav-op={op.id}
                              aria-current={op.id === props.active ? "location" : undefined}
                              title={`${op.method.toUpperCase()} ${op.path}\n${op.summary}`}
                              onClick={(event) => {
                                event.preventDefault();
                                props.onGo(op);
                              }}
                              class={cn(
                                "flex min-h-7 items-center gap-1.5 rounded-md px-1.5 py-1 text-[12.5px] max-lg:min-h-10",
                                op.id === props.active
                                  ? "bg-foreground/[0.09] font-medium text-foreground"
                                  : "text-foreground/75 hover:bg-foreground/5",
                              )}
                            >
                              <b class={cn("w-9 shrink-0 font-mono text-[10px] font-semibold uppercase", METHOD_TEXT[op.method])}>
                                {op.method}
                              </b>
                              <span class="min-w-0 truncate py-0.5">
                                <Highlight text={op.summary} query={props.filter.q()} />
                              </span>
                              <Show when={op.cache}>
                                <i title="Cached" class="ml-auto flex text-accent">
                                  <ZapIcon class="size-3.5" />
                                </i>
                              </Show>
                            </a>
                          </Fold>
                        </li>
                      )}
                    </For>
                  </ul>
                </Fold>
              </Fold>
            );
          }}
        </For>
        <Show when={shownCount() === 0}>
          <p class="p-2 text-[12.5px] text-muted-foreground">
            No endpoint matches. {chipButton("Clear filters", props.filter.clear, true)}
          </p>
        </Show>
        <Show when={!props.filter.filtering()}>
          <div class="flex items-center">
            <span class="w-7 shrink-0" />
            <a
              href="#models"
              onClick={() => props.onAnchor?.()}
              class="flex h-8 flex-1 items-center rounded-lg px-1.5 text-foreground/75 hover:bg-foreground/5"
            >
              Models
            </a>
          </div>
        </Show>
      </nav>
    </div>
  );
}

function chipButton(text: string, onClick: () => void, link = false) {
  return (
    <button
      type="button"
      onClick={onClick}
      class={link ? "text-accent" : "inline-flex h-7 items-center rounded-full border border-border px-2.5 text-[12px] font-medium"}
    >
      {text}
    </button>
  );
}
