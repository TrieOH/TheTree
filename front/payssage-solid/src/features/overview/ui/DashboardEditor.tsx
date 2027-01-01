import type { JSX } from "@solidjs/web";
import { Button, cn, DropdownMenu } from "@trieoh/ui-solid";
import { createSignal, For, Show, untrack } from "solid-js";
import { useBlockDrag } from "./useBlockDrag";
import { BlockSketch } from "./BlockSketch";
import Chevron from "~icons/lucide/chevron-down";
import Layout from "~icons/lucide/layout-dashboard";
import Eye from "~icons/lucide/eye";
import Grip from "~icons/lucide/grip-vertical";
import Previous from "~icons/lucide/arrow-left";
import Next from "~icons/lucide/arrow-right";
import Expand from "~icons/lucide/move-horizontal";
import Shrink from "~icons/lucide/fold-horizontal";
import Remove from "~icons/lucide/x";
import Add from "~icons/lucide/plus";
import Check from "~icons/lucide/check";
import {
  blocks,
  blockWidth,
  labels,
  move,
  presets,
  resizable,
  type Block,
  type DashboardLayout,
} from "../model/dashboard";

export function DashboardEditor(props: {
  hasData: boolean;
  initial: DashboardLayout;
  render: (id: Block) => JSX.Element;
  close: () => void;
  save: (next: DashboardLayout) => void;
}) {
  const [draft, setDraft] = createSignal(untrack(() => props.initial));
  const [preview, setPreview] = createSignal(false);
  const order = () => draft().layout;
  const {
    source: drag,
    target: over,
    point,
    start,
  } = useBlockDrag(order, arrange);
  const available = () => blocks.filter((id) => !order().includes(id));
  const selected = () =>
    Object.entries(presets).find(
      ([, layout]) =>
        layout.join() === order().join() &&
        !draft().wide.some((id) => order().includes(id)),
    )?.[0];
  function arrange(layout: Block[]) {
    setDraft({ ...draft(), layout });
  }
  return (
    <section aria-label="Personalizar visão geral" class="space-y-4">
      <div class="flex flex-wrap items-center justify-between gap-2 border-b border-border/60 pb-4">
        <div class="flex flex-wrap items-center gap-2">
          <DropdownMenu
            ariaLabel="Modelo do painel"
            align="start"
            width={208}
            shortcutScope="none"
            items={Object.entries(presets).map(([name, layout]) => ({
              id: name,
              label: name,
              icon: selected() === name ? <Check /> : undefined,
              onSelect: () => {
                setDraft({ layout, wide: [] });
              },
            }))}
            trigger={(trigger) => (
              <Button
                {...trigger}
                variant="outline"
                size="sm"
                aria-label={`Modelo do painel: ${selected() ?? "Personalizado"}`}
              >
                <Layout class="size-4 text-muted-foreground" />
                {selected() ?? "Personalizado"}
                <Chevron class="size-3.5 text-muted-foreground" />
              </Button>
            )}
          />
          <Show when={!preview()}>
            <DropdownMenu
              ariaLabel="Adicionar bloco"
              align="start"
              width={236}
              shortcutScope="none"
              disabled={!available().length}
              items={available().map((id) => ({
                id,
                label: labels[id],
                icon: <Add />,
                onSelect: () => arrange([...order(), id]),
              }))}
              trigger={(trigger) => (
                <Button
                  {...trigger}
                  disabled={!available().length}
                  variant="ghost"
                  size="sm"
                  class="text-ink"
                >
                  <Add class="size-4" />
                  Adicionar bloco
                </Button>
              )}
            />
          </Show>
        </div>
        <div class="ml-auto flex flex-wrap items-center justify-end gap-1">
          <Show when={props.hasData && order().length > 0}>
            <Button
              variant="ghost"
              size="sm"
              aria-pressed={preview() ? "true" : "false"}
              onClick={() => setPreview(!preview())}
            >
              <Eye class="size-4" />
              {preview() ? "Editar" : "Prévia"}
            </Button>
          </Show>
          <Button variant="ghost" size="sm" onClick={props.close}>
            Cancelar
          </Button>
          <Button
            size="sm"
            disabled={!order().length}
            onClick={() => props.save(draft())}
          >
            <Check class="size-4" />
            Salvar
          </Button>
        </div>
      </div>
      <Show when={drag()} keyed>
        {(id) => (
          <div
            aria-hidden="true"
            class="pointer-events-none fixed top-0 left-0 z-100 flex items-center gap-2 rounded-xl border border-accent/50 bg-card px-4 py-3 text-sm font-medium shadow-xl"
            style={{
              transform: `translate3d(${Math.max(4, Math.min(innerWidth - 252, point().x - 60))}px,${Math.max(4, point().y - 58)}px,0) rotate(-2deg)`,
            }}
          >
            <Grip class="size-4 text-ink" />
            {labels[id]}
          </div>
        )}
      </Show>
      <div data-board="" class="flex flex-wrap gap-4">
        <For
          each={order()}
          fallback={
            <p
              role="status"
              class="mx-auto py-12 text-sm text-muted-foreground"
            >
              Escolha um modelo ou adicione o primeiro bloco.
            </p>
          }
        >
          {(id, index) => {
            const wide = () => draft().wide.includes(id);
            const resize = () =>
              setDraft({
                ...draft(),
                wide: wide()
                  ? draft().wide.filter((item) => item !== id)
                  : [...draft().wide, id],
              });
            const action = (name: string) => name + " · " + labels[id];
            return (
              <article
                class={cn(
                  "group relative min-w-0 grow",
                  !preview() &&
                    "rounded-2xl bg-card ring-1 ring-border/70 motion-safe:transition-shadow hover:shadow-sm focus-within:ring-accent/50",
                  blockWidth(id, draft().wide),
                  drag() === id
                    ? "opacity-40 ring-1 ring-accent/50"
                    : over() === id
                      ? "ring-2 ring-accent/60"
                      : !preview() && "hover:ring-accent/40",
                )}
                data-block={id}
              >
                <Show when={over() === id && drag() !== id}>
                  <span
                    class={cn(
                      "pointer-events-none absolute inset-x-2 h-1 rounded-full bg-accent",
                      order().indexOf(drag()!) < index()
                        ? "-bottom-2.5"
                        : "-top-2.5",
                    )}
                  />
                </Show>
                <Show
                  when={!preview()}
                  fallback={
                    <div inert class="grid h-full min-w-0">
                      {props.render(id)}
                    </div>
                  }
                >
                  <div class="flex flex-wrap items-center gap-1 px-3 pt-2">
                    <div
                      class="flex grow touch-none cursor-grab items-center gap-2 py-2 text-[13px] font-medium select-none active:cursor-grabbing"
                      onPointerDown={(event) => start(event, id)}
                    >
                      <Grip class="size-4 text-muted-foreground" />

                      {labels[id]}
                    </div>
                    <div class="ml-auto flex items-center text-muted-foreground motion-safe:transition-opacity [@media(hover:hover)]:opacity-0 group-hover:opacity-100 group-focus-within:opacity-100 [&_button]:size-8 [&_svg]:size-3.5">
                      <Button
                        variant="ghost"
                        size="icon"
                        title={action("Mover para antes")}
                        aria-label={action("Mover para antes")}
                        disabled={!index()}
                        onClick={() => arrange(move(order(), id, index() - 1))}
                      >
                        <Previous />
                      </Button>
                      <Button
                        variant="ghost"
                        size="icon"
                        title={action("Mover para depois")}
                        aria-label={action("Mover para depois")}
                        disabled={index() === order().length - 1}
                        onClick={() => arrange(move(order(), id, index() + 1))}
                      >
                        <Next />
                      </Button>
                      <Show when={resizable(id)}>
                        <Button
                          variant="ghost"
                          size="icon"
                          title={
                            wide() ? "Largura automática" : "Linha inteira"
                          }
                          aria-label={action("Linha inteira")}
                          aria-pressed={wide() ? "true" : "false"}
                          class={cn(wide() && "text-ink bg-accent/10")}
                          onClick={resize}
                        >
                          <Show when={wide()} fallback={<Expand />}>
                            <Shrink />
                          </Show>
                        </Button>
                      </Show>
                      <Button
                        variant="ghost"
                        size="icon"
                        title={action("Remover")}
                        aria-label={action("Remover")}
                        onClick={() =>
                          arrange(order().filter((item) => item !== id))
                        }
                      >
                        <Remove />
                      </Button>
                    </div>
                  </div>
                  <BlockSketch id={id} />
                </Show>
              </article>
            );
          }}
        </For>
      </div>
    </section>
  );
}
