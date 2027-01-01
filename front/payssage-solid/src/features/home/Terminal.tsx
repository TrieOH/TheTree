import { For, Show } from "solid-js";
import {
  Button,
  EmptyState,
  Kbd,
  SearchInput,
  createHotkeys,
} from "@trieoh/ui-solid";
import Enter from "~icons/lucide/corner-down-left";
import { routes } from "./operations";
import type { Explorer } from "./explorer";
import { CommandPanel } from "./CommandPanel";

const shortcut = { key: "k", modifiers: ["Mod"] } as const;

function OperationPicker(props: { explorer: Explorer }) {
  const state = props.explorer;
  let search!: HTMLInputElement;
  let list!: HTMLDivElement;
  const reset = () => {
    state.filter("");
    search.focus();
  };
  createHotkeys(
    () => [
      {
        hotkey: shortcut,
        callback: () => {
          search.focus();
          search.select();
        },
      },
    ],
    { ignoreInputs: false },
  );
  function navigate(e: KeyboardEvent) {
    if (e.isComposing) return;
    if (e.key === "Escape") {
      e.preventDefault();
      reset();
      return;
    }
    const selected = state.current();
    if (!selected) return;
    if (e.key === "Enter" && e.target === search) {
      state.focusOutput();
      return;
    }
    if (e.key !== "ArrowDown" && e.key !== "ArrowUp") return;
    e.preventDefault();
    const items = state.results();
    const next =
      (items.indexOf(selected) +
        (e.key === "ArrowDown" ? 1 : -1) +
        items.length) %
      items.length;
    state.select(items[next]);
    const item = list.children[next] as HTMLElement;
    item.scrollIntoView({ block: "nearest" });
    if (e.target !== search) item.focus();
  }
  return (
    <div
      class="flex min-w-0 flex-col border-border bg-card md:border-r"
      onKeyDown={navigate}
    >
      <div class="flex h-13 shrink-0 items-center border-b border-border px-2 focus-within:border-accent">
        <SearchInput
          ref={(el) => {
            search = el;
          }}
          value={state.query()}
          onInput={(e) => state.filter(e.currentTarget.value)}
          class="min-w-0 flex-1 [&_input]:border-0 [&_input]:bg-transparent [&_input]:shadow-none [&_input:focus-visible]:ring-0 [&_input:focus-visible]:ring-offset-0"
          aria-label="Buscar operação"
          placeholder="Buscar operação ou rota"
        />
        <Kbd keys={shortcut} class="mr-3 max-lg:hidden" />
      </div>
      <div
        ref={(el) => {
          list = el;
          state.listRef(el);
        }}
        class="h-34 overflow-y-auto overscroll-contain p-1.5 scrollbar-thin md:h-console md:grow md:p-2"
      >
        <For
          each={state.results()}
          fallback={
            <EmptyState
              variant="plain"
              glow={false}
              class="[&_h3]:text-sm"
              title="Nenhuma operação encontrada"
              action={
                <Button variant="link" onClick={reset}>
                  Limpar busca
                </Button>
              }
            />
          }
        >
          {(op) => (
            <Button
              variant="ghost"
              aria-pressed={state.current() === op ? "true" : "false"}
              class="group flex h-10 w-full justify-start whitespace-normal items-center gap-3 rounded-md px-3 text-left text-sm font-medium hover:bg-muted aria-pressed:bg-accent/12 aria-pressed:text-ink md:h-12"
              onClick={() => state.select(op)}
            >
              <span class="w-11 shrink-0 font-mono text-xs font-semibold">
                {op.method}
              </span>
              {op.title}
              <Enter class="ml-auto size-4 shrink-0 opacity-0 group-aria-pressed:opacity-100" />
            </Button>
          )}
        </For>
      </div>
      <div class="hidden h-13 shrink-0 items-center justify-between gap-2 border-t border-border px-4 text-xs text-muted-foreground lg:flex [&>span]:flex [&>span]:items-center [&>span]:gap-1.5">
        <span>
          <Kbd keys="ArrowUp" /> <Kbd keys="ArrowDown" /> Navegar
        </span>
        <span>
          <Kbd keys="Enter" /> Abrir
        </span>
        <span>
          <Kbd keys="Escape" /> Limpar
        </span>
      </div>
    </div>
  );
}

export function Terminal(props: { explorer: Explorer }) {
  const state = props.explorer;
  return (
    <>
      <section
        aria-label="Explorar a API"
        class="grid overflow-hidden rounded-2xl border border-border shadow-xl md:grid-cols-[37%_minmax(0,1fr)]"
      >
        <OperationPicker explorer={state} />
        <div
          ref={state.outputRef}
          tabindex={-1}
          class="flex min-w-0 flex-col bg-code/96 focus-visible:-outline-offset-2"
        >
          <Show
            when={state.current()}
            keyed
            fallback={
              <section class="my-auto px-5 py-6 md:px-10">
                <h3 class="mb-3 font-mono text-xs text-muted-foreground">
                  <span class="mr-2 text-ink" aria-hidden="true">
                    ›_
                  </span>
                  Rotas sugeridas
                </h3>
                <For
                  each={[routes.createPix, routes.status, routes.connectSeller]}
                >
                  {(op) => (
                    <Button
                      variant="ghost"
                      class="group flex h-auto w-full justify-start gap-3 border-t border-border rounded-none px-1 py-3 text-left whitespace-normal"
                      onClick={() => state.open(op)}
                    >
                      <span class="w-9 shrink-0 font-mono text-xs text-ink">
                        {op.method}
                      </span>
                      <span class="min-w-0">
                        {op.title}
                        <code class="mt-1 block text-xs text-muted-foreground wrap-anywhere">
                          {op.path}
                        </code>
                      </span>
                      <Enter
                        aria-hidden="true"
                        class="ml-auto size-4 shrink-0 text-muted-foreground group-hover:text-ink"
                      />
                    </Button>
                  )}
                </For>
              </section>
            }
          >
            {(operation) => (
              <CommandPanel
                operation={operation}
                view={state.view()}
                onView={state.setView}
              />
            )}
          </Show>
        </div>
      </section>
      <p class="py-3 font-mono text-xs text-muted-foreground">
        Exemplos locais · Nenhuma requisição enviada
      </p>
    </>
  );
}
