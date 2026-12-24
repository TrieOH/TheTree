import { shapeClass, type Shape } from "./lib/shape";
import { Portal, type JSX } from "@solidjs/web";
import { For, Show, createEffect, createMemo, createSignal, createUniqueId, onCleanup, untrack } from "solid-js";
import ChevronsUpDownIcon from "~icons/lucide/chevrons-up-down";
import SearchIcon from "~icons/lucide/search";
import CheckIcon from "~icons/lucide/check";
import { cn } from "./lib/cn";

export interface ComboboxOption {
  value: string;
  label: string;
  description?: string;
  disabled?: boolean;
}

export interface ComboboxProps {
  variant?: "default" | "underline";
  label?: string;
  shape?: Shape;
  size?: "default" | "sm";
  id?: string;
  "aria-describedby"?: string;
  "aria-label"?: string;
  value?: string;
  options: readonly ComboboxOption[];
  placeholder: string;
  searchPlaceholder?: string;
  searchable?: boolean;
  emptyMessage?: string;
  disabled?: boolean;
  icon?: JSX.Element;
  iconOnly?: boolean;
  class?: string;
  className?: string;
  triggerClass?: string;
  triggerClassName?: string;
  dropdownClass?: string;
  dropdownClassName?: string;
  onChange: (value: string) => void;
}

export function Combobox(props: ComboboxProps): JSX.Element {
  const [open, setOpen] = createSignal(false);
  const [query, setQuery] = createSignal("");
  const [highlightedIndex, setHighlightedIndex] = createSignal(0);
  const [position, setPosition] = createSignal({ top: 0, left: 0, width: 0 });

  let containerRef: HTMLDivElement | undefined;
  let dropdownRef: HTMLDivElement | undefined;
  let inputRef: HTMLInputElement | undefined;

  const isSm = () => props.size === "sm";
  const listId = createUniqueId();

  const updatePosition = () => {
    if (!containerRef) return;
    const rect = containerRef.getBoundingClientRect();
    const margin = 8;
    const minMenuWidth = props.iconOnly ? 190 : isSm() ? 150 : 0;
    const width = Math.max(
      minMenuWidth,
      Math.min(rect.width, window.innerWidth - margin * 2),
    );
    const height = Math.min(
      dropdownRef?.getBoundingClientRect().height || 280,
      window.innerHeight - margin * 2,
    );
    const below = window.innerHeight - rect.bottom - margin;
    const above = rect.top - margin;
    const top =
      below < height + 4 && above > below
        ? rect.top - height - 4
        : rect.bottom + 4;

    setPosition({
      top: Math.max(
        margin,
        Math.min(top, window.innerHeight - height - margin),
      ),
      left: Math.max(
        margin,
        Math.min(rect.left, window.innerWidth - width - margin),
      ),
      width,
    });
  };

  createEffect(
    () => open(),
    (isOpen) => {
      if (!isOpen) return;

      updatePosition();

      const handlePointerDown = (event: MouseEvent) => {
        const target = event.target as Node | null;
        if (
          (containerRef && containerRef.contains(target)) ||
          (dropdownRef && dropdownRef.contains(target))
        ) {
          return;
        }
        setOpen(false);
      };

      const handleKeyDown = (event: KeyboardEvent) => {
        if (event.key === "Escape") {
          setOpen(false);
        }
      };

      const handleScrollOrResize = () => {
        updatePosition();
      };

      document.addEventListener("pointerdown", handlePointerDown);
      document.addEventListener("keydown", handleKeyDown);
      window.removeEventListener("scroll", handleScrollOrResize, true);
      window.removeEventListener("resize", handleScrollOrResize);
      window.addEventListener("scroll", handleScrollOrResize, true);
      window.addEventListener("resize", handleScrollOrResize);

      // Read once on open; the highlight is local state from here on.
      untrack(() => {
        if (!showSearch()) {
          const selected = visible().findIndex((o) => o.value === props.value);
          setHighlightedIndex(Math.max(0, selected));
        }
      });
      setTimeout(() => inputRef?.focus(), 0);

      return () => {
        document.removeEventListener("pointerdown", handlePointerDown);
        document.removeEventListener("keydown", handleKeyDown);
        window.removeEventListener("scroll", handleScrollOrResize, true);
        window.removeEventListener("resize", handleScrollOrResize);
      };
    },
  );

  const selectedOption = createMemo(() =>
    props.options.find((option) => option.value === props.value),
  );

  const visible = createMemo(() => {
    const q = query().trim().toLowerCase();
    if (!q) return props.options;
    return props.options.filter(
      (opt) =>
        opt.label.toLowerCase().includes(q) ||
        (opt.description && opt.description.toLowerCase().includes(q)),
    );
  });

  const showSearch = () =>
    props.searchable ??
    (props.options.length > 5 || Boolean(props.searchPlaceholder));

  const choose = (option: ComboboxOption | undefined) => {
    if (!option || option.disabled) return;
    props.onChange(option.value);
    setOpen(false);
    setQuery("");
  };

  // Without a search box focus stays on the trigger: arrows move the
  // highlight (aria-activedescendant), letters jump, Enter/Space choose.
  let typed = "",
    typedTimer: ReturnType<typeof setTimeout> | undefined,
    swallowSpaceUp = false;
  const highlight = (index: number) => {
    setHighlightedIndex(index);
    document
      .getElementById(`${listId}-${index}`)
      ?.scrollIntoView({ block: "nearest" });
  };
  onCleanup(() => clearTimeout(typedTimer));
  const onTriggerKeyDown = (event: KeyboardEvent) => {
    if (showSearch()) return;
    const list = visible();
    const enabled = list
      .map((option, index) => (option.disabled ? -1 : index))
      .filter((index) => index >= 0);
    if (!enabled.length) return;
    const move = (step: 1 | -1) => {
      const at = enabled.indexOf(highlightedIndex());
      const next =
        at < 0
          ? enabled[step === 1 ? 0 : enabled.length - 1]
          : enabled[(at + step + enabled.length) % enabled.length];
      highlight(next);
    };
    if (!open()) {
      if (event.key === "ArrowDown" || event.key === "ArrowUp") {
        event.preventDefault();
        setOpen(true);
      }
      return;
    }
    if (event.key === "ArrowDown") move(1);
    else if (event.key === "ArrowUp") move(-1);
    else if (event.key === "Home") highlight(enabled[0]);
    else if (event.key === "End") highlight(enabled[enabled.length - 1]);
    else if (event.key === "Enter" || event.key === " ") {
      swallowSpaceUp = event.key === " ";
      choose(list[highlightedIndex()]);
    }
    else if (event.key === "Tab") {
      setOpen(false);
      return;
    } else if (event.key.length === 1 && !event.ctrlKey && !event.metaKey) {
      clearTimeout(typedTimer);
      typed += event.key.toLocaleLowerCase();
      typedTimer = setTimeout(() => (typed = ""), 500);
      const match = enabled.find((index) =>
        list[index].label.toLocaleLowerCase().startsWith(typed),
      );
      if (match !== undefined) highlight(match);
    } else return;
    event.preventDefault();
  };
  const onTriggerKeyUp = (event: KeyboardEvent) => {
    if (event.key === " " && swallowSpaceUp) {
      swallowSpaceUp = false;
      event.preventDefault();
    }
  };
  const activeId = () =>
    open() && !showSearch() && visible()[highlightedIndex()]
      ? `${listId}-${highlightedIndex()}`
      : undefined;

  const underlined = () => props.variant === "underline";
  const triggerCls = createMemo(() =>
    cn(
      "flex w-full items-center justify-between text-sm text-foreground transition-colors outline-none",
      "disabled:cursor-not-allowed disabled:opacity-50 cursor-pointer",
      underlined()
        ? [
            "peer rounded-t-md border-b border-input bg-transparent px-3 enabled:hover:bg-muted focus:border-primary focus:shadow-[inset_0_-1px_var(--primary)] aria-expanded:border-primary",
            props.label ? "h-16 pt-6 pb-2" : isSm() ? "h-8 text-xs" : "h-9",
            shapeClass(props.shape ?? "soft"),
            "rounded-b-none",
          ]
        : [
            "border border-border bg-background hover:bg-muted focus-visible:ring-2 focus-visible:ring-ring focus-visible:ring-offset-2",
            shapeClass(props.shape ?? "soft"),
            isSm() ? "h-8 px-2.5 text-xs" : "h-9 px-3 text-sm",
          ],
      props.triggerClass ?? props.triggerClassName,
    ),
  );

  return (
    <div
      ref={(el) => (containerRef = el)}
      class={cn(
        "relative inline-block w-full",
        props.class ?? props.className,
      )}
    >
      <Show
        when={!props.iconOnly}
        fallback={
          <button
            type="button"
            id={props.id}
            aria-describedby={props["aria-describedby"]}
            aria-label={props["aria-label"] ?? props.placeholder}
            aria-expanded={open() ? "true" : "false"}
            aria-haspopup="listbox"
            aria-controls={open() ? listId : undefined}
            aria-activedescendant={activeId()}
            disabled={props.disabled}
            onClick={() => setOpen(!open())}
            onKeyDown={onTriggerKeyDown}
            onKeyUp={onTriggerKeyUp}
            class={cn(
              "flex items-center justify-center border border-border bg-background text-foreground transition-colors outline-none",
              "hover:bg-muted focus-visible:ring-2 focus-visible:ring-ring focus-visible:ring-offset-2",
              "disabled:cursor-not-allowed disabled:opacity-50 cursor-pointer",
              shapeClass(props.shape ?? "soft"),
              isSm() ? "size-8" : "size-9",
              props.triggerClass ?? props.triggerClassName,
            )}
          >
            {props.icon}
          </button>
        }
      >
        <button
          type="button"
          id={props.id}
          aria-describedby={props["aria-describedby"]}
          aria-label={props["aria-label"] ?? (underlined() ? props.label : undefined)}
          aria-expanded={open() ? "true" : "false"}
          aria-haspopup="listbox"
          aria-controls={open() ? listId : undefined}
          aria-activedescendant={activeId()}
          disabled={props.disabled}
          onClick={() => setOpen(!open())}
          onKeyDown={onTriggerKeyDown}
          onKeyUp={onTriggerKeyUp}
          class={triggerCls()}
        >
          <span class="flex min-w-0 items-center gap-2 truncate">
            <Show when={props.icon}>
              <span class="shrink-0">{props.icon}</span>
            </Show>
            <span
              class={cn(
                "block truncate",
                !selectedOption() && "text-muted-foreground",
              )}
            >
              {selectedOption()?.label ?? props.placeholder}
            </span>
          </span>
          <ChevronsUpDownIcon class="size-4 shrink-0 text-muted-foreground opacity-50" />
        </button>
        <Show when={underlined() && props.label}>
          <span aria-hidden="true" class="pointer-events-none absolute start-3 top-2 text-xs font-medium text-muted-foreground peer-focus:text-primary peer-disabled:opacity-50">
            {props.label}
          </span>
        </Show>
      </Show>

      <Show when={open()}>
        {/* Mounted inside an enclosing dialog (focus containment) and shown in the
            browser top layer, so a modal's overlay can't cover it. */}
        <Portal mount={containerRef?.closest('[role="dialog"]') ?? undefined}>
          <div
            ref={(el) => {
              dropdownRef = el;
              queueMicrotask(() => {
                if (typeof el.showPopover === "function" && el.isConnected) el.showPopover();
                updatePosition();
              });
            }}
            popover="manual"
            style={{
              margin: "0",
              inset: "auto",
              position: "fixed",
              top: `${position().top}px`,
              left: `${position().left}px`,
              width: `${position().width}px`,
            }}
            class={cn(
              "z-50 overflow-hidden border border-border bg-popover text-popover-foreground shadow-md animate-in fade-in-0 zoom-in-95",
              shapeClass(props.shape ?? "soft"),
              props.dropdownClass ?? props.dropdownClassName,
            )}
          >
            <Show when={showSearch()}>
              <div class="flex items-center border-b border-border px-2.5 py-1.5">
                <SearchIcon class="mr-2 size-3.5 shrink-0 text-muted-foreground opacity-50" />
                <input
                  ref={(el) => (inputRef = el)}
                  value={query()}
                  onInput={(event) => {
                    setQuery(event.currentTarget.value);
                    setHighlightedIndex(0);
                  }}
                  placeholder={props.searchPlaceholder ?? "Buscar…"}
                  onKeyDown={(event) => {
                    if (event.key === "ArrowDown") {
                      event.preventDefault();
                      setHighlightedIndex((idx) =>
                        Math.min(idx + 1, visible().length - 1),
                      );
                    } else if (event.key === "ArrowUp") {
                      event.preventDefault();
                      setHighlightedIndex((idx) => Math.max(idx - 1, 0));
                    } else if (event.key === "Enter") {
                      event.preventDefault();
                      choose(visible()[highlightedIndex()]);
                    }
                  }}
                  class="h-7 min-w-0 flex-1 bg-transparent text-sm outline-none placeholder:text-muted-foreground"
                />
              </div>
            </Show>
            <ul
              id={listId}
              role="listbox"
              class="max-h-60 overflow-y-auto p-1 text-popover-foreground"
            >
              <Show
                when={visible().length > 0}
                fallback={
                  <li class="px-3 py-2 text-center text-xs text-muted-foreground">
                    {props.emptyMessage ?? "Nenhum resultado"}
                  </li>
                }
              >
                <For each={visible()}>
                  {(option, idx) => (
                    <li
                      id={`${listId}-${idx()}`}
                      role="option"
                      aria-selected={option.value === props.value ? "true" : "false"}
                      aria-disabled={option.disabled ? "true" : undefined}
                      onMouseEnter={() => setHighlightedIndex(idx())}
                      onClick={() => choose(option)}
                      class={cn(
                        "relative flex w-full items-center justify-between gap-2 rounded-sm cursor-pointer select-none",
                        isSm() ? "px-2 py-1.5 text-xs" : "px-3 py-2 text-sm",
                        option.disabled && "pointer-events-none opacity-50",
                        option.value === props.value
                          ? "bg-accent text-accent-foreground"
                          : idx() === highlightedIndex()
                            ? "bg-muted text-foreground"
                            : "hover:bg-muted text-foreground",
                      )}
                    >
                      <span class="min-w-0">
                        <span class="block truncate">{option.label}</span>
                        <Show when={option.description}>
                          <span class="block truncate text-xs text-muted-foreground">
                            {option.description}
                          </span>
                        </Show>
                      </span>
                      <Show when={option.value === props.value}>
                        <CheckIcon class="size-3.5 shrink-0" />
                      </Show>
                    </li>
                  )}
                </For>
              </Show>
            </ul>
          </div>
        </Portal>
      </Show>
    </div>
  );
}
