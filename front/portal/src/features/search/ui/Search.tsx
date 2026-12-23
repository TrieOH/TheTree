import { useLocation } from "@tanstack/solid-router";
import { cn } from "@trieoh/ui-solid";
import { For, Match, Show, Switch, createEffect, createMemo, createSignal, flush, onSettled, untrack } from "solid-js";
import CloseIcon from "~icons/lucide/x";
import SearchIcon from "~icons/lucide/search";
import { loadApi } from "@/features/api-reference/model";
import { SERVICES } from "@/features/catalog/services";
import { loadIssues } from "@/features/issues/api";
import { isOpen } from "@/features/issues/model";
import { KINDS, buildIndex, type EntryKind, type SearchIndex } from "../entries";
import { levelsOf, pathKey, search, type Pages, type TrieNode } from "../trie";
import { Levels } from "./Levels";
import { Peek } from "./Peek";
import { Tree } from "./Tree";

/** Read once, the first time someone searches. */
let loading: Promise<SearchIndex> | undefined;
const loadIndex = () =>
  (loading ??= Promise.all([
    Promise.all(SERVICES.map(async ({ id }) => ({ service: id, api: await loadApi(id).catch(() => null) }))),
    loadIssues().then(
      (payload) => payload.issues.filter(isOpen),
      () => [],
    ),
  ]).then(([apis, issues]) => buildIndex({ apis, issues })));

const EXAMPLES = ["log", "schema project", "refund", "badge", "429", "container"];
const COUNTED: readonly EntryKind[] = ["endpoint", "schema", "error", "decision", "issue"];

const writing = (target: EventTarget | null) =>
  target instanceof HTMLElement && (target.isContentEditable || /^(INPUT|TEXTAREA|SELECT)$/.test(target.tagName));

/** Search over everything in the portal: start typing anywhere, or press `/`. */
export function Search() {
  const [open, setOpen] = createSignal(false, { name: "search-open" });
  const [query, setQuery] = createSignal("", { name: "search-query" });
  const [index, setIndex] = createSignal<SearchIndex | null>(null, { name: "search-index" });
  const [path, setPath] = createSignal<readonly string[]>([], { name: "search-path" });
  const [cursor, setCursor] = createSignal(-1, { name: "search-cursor" });
  const [pages, setPages] = createSignal<Pages>({}, { name: "search-pages" });
  const [wide, setWide] = createSignal(true, { name: "search-wide" });
  const location = useLocation();
  let headerInput: HTMLInputElement | undefined;
  let phoneInput: HTMLInputElement | undefined;
  let panel: HTMLDivElement | undefined;
  const input = () => (untrack(wide) ? headerInput : phoneInput);

  const root = createMemo(
    () => {
      const ready = index();
      return ready ? search(ready, query()) : null;
    },
    { name: "search-root" },
  );
  const levels = createMemo(
    () => {
      const top = root();
      return top ? levelsOf(top, path(), pages()) : [];
    },
    { name: "search-levels" },
  );
  /** What the panel shows: the one under the cursor, else the open one, else the best guess. */
  const shown = createMemo(
    () => {
      const under: TrieNode | undefined = levels()[path().length]?.kids[cursor()];
      for (const node of [under, ...levels().map((level) => level.node).reverse()]) {
        if (node?.entry) return { entry: node.entry, best: false };
        if (node?.first) return { entry: node.first, best: true };
      }
      return null;
    },
    { name: "search-shown" },
  );

  const reset = () => {
    setPath([]);
    setCursor(-1);
    setPages({});
  };
  const type = (text: string) => {
    setQuery(text);
    reset();
  };
  const show = () => {
    setOpen(true);
    void loadIndex().then(setIndex);
  };
  const close = () => {
    setOpen(false);
    type("");
    headerInput?.blur();
  };
  /** Opens the search with something already in it, and the caret after it. */
  const start = (text: string) => {
    show();
    type(text);
    // Right now and not a frame later: a phone only brings its keyboard up for
    // a field that gets focus during the tap.
    flush();
    const field = input();
    field?.focus();
    field?.setSelectionRange(text.length, text.length);
  };

  /** Goes into a word or a thing; pressing the open one again goes back out. */
  const pick = (depth: number, at: number) => {
    const node = levels()[depth]?.kids[at];
    if (!node) return;
    const before = path().slice(0, depth);
    if (node.page !== undefined) {
      setPages({ ...pages(), [pathKey(before)]: node.page });
      setPath(before);
      setCursor(-1);
    } else if (path()[depth] === node.id) {
      setPath(before);
      setCursor(at);
    } else if (node.kids().length > 0 || !wide()) {
      setPath([...before, node.id]);
      setCursor(-1);
    } else {
      setPath(before);
      setCursor(at);
    }
    panel?.scrollTo({ top: 0 });
  };
  const back = () => {
    const last = path()[path().length - 1];
    const at = levels()[path().length - 1]?.kids.findIndex((kid) => kid.id === last) ?? -1;
    setPath(path().slice(0, -1));
    setCursor(at);
  };

  const onKey = (event: KeyboardEvent) => {
    if (event.defaultPrevented || event.ctrlKey || event.metaKey || event.altKey) return;
    const typing = writing(event.target);
    if (!open()) {
      // The API viewer has its own "/", for its own list.
      const slash = event.key === "/" && !document.querySelector<HTMLElement>('[data-api-filter="primary"]')?.offsetParent;
      if (typing || !(slash || /^[a-z0-9]$/i.test(event.key))) return;
      if (document.querySelector("[aria-modal=true]")) return;
      event.preventDefault();
      start(slash ? "" : event.key);
      return;
    }
    if (event.key === "Escape") {
      event.preventDefault();
      close();
      return;
    }
    if (!typing && /^[a-z0-9]$/i.test(event.key)) {
      event.preventDefault();
      start(query() + event.key);
      return;
    }
    if (event.key === "Enter" && !(event.target instanceof HTMLButtonElement) && !(event.target instanceof HTMLAnchorElement)) {
      event.preventDefault();
      panel?.querySelector<HTMLElement>("[data-open]")?.click();
      return;
    }
    const kids = levels()[path().length]?.kids ?? [];
    const field = event.target instanceof HTMLInputElement ? event.target : null;
    const atEnd = !field || field.selectionStart === field.value.length;
    if ((event.key === "ArrowDown" || event.key === "ArrowUp") && kids.length > 0) {
      event.preventDefault();
      const step = event.key === "ArrowDown" ? 1 : -1;
      setCursor(cursor() < 0 ? (step > 0 ? 0 : kids.length - 1) : (cursor() + step + kids.length) % kids.length);
    } else if (event.key === "ArrowRight" && atEnd && kids.length > 0) {
      event.preventDefault();
      if (cursor() < 0) setCursor(0);
      else if (kids[cursor()].page !== undefined || kids[cursor()].kids().length > 0) pick(path().length, cursor());
    } else if (event.key === "ArrowLeft" && path().length > 0) {
      event.preventDefault();
      back();
    }
  };

  onSettled(() => {
    const media = window.matchMedia("(min-width: 1024px)");
    const measure = () => setWide(media.matches);
    measure();
    media.addEventListener("change", measure);
    document.addEventListener("keydown", onKey);
    return () => {
      media.removeEventListener("change", measure);
      document.removeEventListener("keydown", onKey);
    };
  });
  // Any way of leaving the page closes it.
  createEffect(
    () => location().href,
    () => {
      if (untrack(open)) close();
    },
  );
  // The page behind stays where it was.
  createEffect(open, (isShown) => {
    document.documentElement.style.overflow = isShown ? "hidden" : "";
  });

  const peek = () => (
    <Show when={shown()}>
      {(found) => <Peek entry={found().entry} best={found().best} index={index()!} onFind={(text) => start(text)} onOpen={close} />}
    </Show>
  );
  const field = "min-w-0 flex-1 border-0 bg-transparent text-foreground outline-none placeholder:text-muted-foreground";

  return (
    <>
      <label class="flex h-9 w-[266px] cursor-text items-center gap-2 rounded-lg border border-border bg-card px-3 text-muted-foreground focus-within:border-accent max-lg:hidden">
        <SearchIcon class="size-4 shrink-0" aria-hidden="true" />
        <input
          ref={(element) => {
            headerInput = element;
          }}
          value={query()}
          onFocus={show}
          onInput={(event) => type(event.currentTarget.value)}
          placeholder="Type to search"
          aria-label="Search everything"
          aria-expanded={open() ? "true" : "false"}
          autocomplete="off"
          spellcheck={false}
          class={cn(field, "text-[14.5px]")}
        />
        <kbd class="rounded border border-border px-1.5 py-0.5 font-mono text-[11px] leading-none">{open() ? "Esc" : "/"}</kbd>
      </label>
      <button
        type="button"
        aria-label="Search everything"
        onClick={() => start("")}
        class="grid size-9 place-items-center rounded-lg text-muted-foreground hover:bg-foreground/5 hover:text-foreground focus-visible:outline-2 focus-visible:outline-ring lg:hidden"
      >
        <SearchIcon class="size-[19px]" />
      </button>

      <Show when={open()}>
        <div role="search" aria-label="Search" class="fixed inset-0 z-50 flex flex-col bg-background lg:top-14 lg:z-40">
          <Show when={!wide()}>
            <div class="flex h-14 shrink-0 items-center gap-3 border-b border-border px-4 text-muted-foreground">
              <SearchIcon class="size-[18px] shrink-0" aria-hidden="true" />
              <input
                ref={(element) => {
                  phoneInput = element;
                }}
                value={query()}
                onInput={(event) => type(event.currentTarget.value)}
                placeholder="Type to search"
                aria-label="Search everything"
                autocomplete="off"
                autocapitalize="none"
                spellcheck={false}
                enterkeyhint="search"
                class={cn(field, "text-[16px]")}
              />
              <button type="button" aria-label="Close search" onClick={close} class="-mr-2 grid size-10 place-items-center">
                <CloseIcon class="size-5" />
              </button>
            </div>
          </Show>

          <Switch>
            <Match when={query().trim() === ""}>
              <Start index={index()} onPick={start} />
            </Match>
            <Match when={!index()}>
              <p class="px-4 py-6 text-muted-foreground sm:px-8">Getting everything ready...</p>
            </Match>
            <Match when={!root()}>
              <div class="px-4 py-6 sm:px-8">
                <h2 class="font-heading text-[24px] font-semibold tracking-[-0.035em]">Nothing starts with "{query().trim()}"</h2>
                <p class="mt-1 text-muted-foreground">Try part of a path, a schema, an error or an issue number.</p>
              </div>
            </Match>
            <Match when={wide()}>
              <div class="grid min-h-0 flex-1 grid-cols-[510px_minmax(0,1fr)]">
                <Tree levels={levels()} path={path()} cursor={cursor()} onPick={pick} />
                <div
                  ref={(element) => {
                    panel = element;
                  }}
                  class="overflow-y-auto border-l border-border bg-card px-6 py-5"
                >
                  <div class="max-w-[640px]">{peek()}</div>
                </div>
              </div>
              <div class="flex h-[38px] shrink-0 items-center gap-5 border-t border-border px-5 text-[13px] text-muted-foreground">
                <nav aria-label="Where you are" class="min-w-0 flex-1 truncate">
                  <For each={levels()} keyed={false}>
                    {(level, depth) => (
                      <>
                        <Show when={depth > 0}> / </Show>
                        <button
                          type="button"
                          class="hover:text-foreground"
                          onClick={() => {
                            setPath(path().slice(0, depth));
                            setCursor(-1);
                          }}
                        >
                          {level().node.label}
                        </button>
                      </>
                    )}
                  </For>
                </nav>
                <span class="shrink-0">Up and Down move, Right goes in, Left goes back, Enter opens</span>
              </div>
            </Match>
            <Match when={!wide()}>
              <div
                ref={(element) => {
                  panel = element;
                }}
                class="min-h-0 flex-1 overflow-y-auto overscroll-contain"
              >
                <Levels levels={levels()} onPick={(at) => pick(path().length, at)} onBack={back}>
                  {peek()}
                </Levels>
              </div>
            </Match>
          </Switch>
        </div>
      </Show>
    </>
  );
}

/** Before anything is typed: what there is, and a few things to try. */
function Start(props: { index: SearchIndex | null; onPick: (text: string) => void }) {
  const count = (kind: EntryKind) => props.index?.entries.filter((entry) => entry.kind === kind).length;
  return (
    <div class="overflow-y-auto px-4 py-7 sm:px-8">
      <h2 class="font-heading text-[30px] font-semibold leading-tight tracking-[-0.05em]">Type anything. Every part of the portal answers.</h2>
      <dl class="mt-5 flex flex-wrap gap-x-9 gap-y-3">
        <For each={COUNTED}>
          {(kind) => (
            <div class="flex flex-col-reverse">
              <dt class="text-muted-foreground">{kind === "issue" ? "open issues" : KINDS[kind].toLowerCase()}</dt>
              <dd class="font-heading text-[25px] font-semibold leading-tight tracking-[-0.04em] tabular-nums">{count(kind) ?? "..."}</dd>
            </div>
          )}
        </For>
      </dl>
      <p class="mb-2 mt-7 text-muted-foreground">For example</p>
      <div class="flex flex-wrap gap-2">
        <For each={EXAMPLES}>
          {(word) => (
            <button type="button" onClick={() => props.onPick(word)} class="rounded-md border border-border px-3 py-1.5 font-mono text-[13px] hover:border-accent hover:text-accent">
              {word}
            </button>
          )}
        </For>
      </div>
    </div>
  );
}
