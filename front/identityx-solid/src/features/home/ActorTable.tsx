import { Show } from "solid-js";
import { focusIndex } from "./focus";
import Box from "~icons/lucide/box";
import Check from "~icons/lucide/check";
import Ellipsis from "~icons/lucide/ellipsis";
import KeyRound from "~icons/lucide/key-round";
import ListFilter from "~icons/lucide/list-filter";
import Search from "~icons/lucide/search";
import UserRound from "~icons/lucide/user-round";
import Users from "~icons/lucide/users";
import { createMemo, createSignal, For } from "solid-js";
import { cn, Popover } from "@trieoh/ui-solid";
import { Logo } from "./Brand";
import {
  Avatar,
  field,
  previewButton,
  previewCard,
  serviceIcon,
  Toolbar,
} from "./PreviewUI";

const actors = [
  {
    name: "Leo Martins",
    type: "Human",
    method: "GitHub",
    active: "Just now",
    initials: "LM",
  },
  {
    name: "billing-worker",
    type: "Service",
    method: "API key",
    active: "4 min ago",
  },
  {
    name: "Ana Kim",
    type: "Human",
    method: "Google",
    active: "12 min ago",
    initials: "AK",
  },
  {
    name: "deploy-bot",
    type: "Service",
    method: "API key",
    active: "18 min ago",
  },
] as const;

type Actor = (typeof actors)[number];

const filters = [
  { name: "All actors", value: "", icon: Users },
  { name: "Human", value: "Human", icon: UserRound },
  { name: "Service", value: "Service", icon: Box },
] as const;

// The filter and details popups render outside the home theme.
const popup =
  "rounded-[11px] border border-input bg-card font-['IdentityX_Geist',sans-serif] text-sm/[normal] tracking-[-0.016em] text-foreground shadow-[0_10px_30px_#0008]";
const cell = "px-1 panel-xs:px-[7px] panel-sm:px-[9px] panel-lg:px-3.5";
const moreCell = "w-10 panel-sm:w-13 panel-sm:pr-2";
const cellContent =
  "flex items-center gap-1 panel-xs:gap-[7px] panel-sm:gap-2.5";

function ActorDetails(props: { actor: Actor }) {
  return (
    <Popover
      ariaLabel={props.actor.name}
      align="end"
      width={222}
      class={cn(popup, "p-4 motion-safe:animate-[ix-reveal_160ms_ease-out]")}
      trigger={(trigger) => (
        <button
          type="button"
          {...trigger}
          class={cn(previewButton, "grid w-10 place-items-center")}
          aria-label={`Details for ${props.actor.name}`}
        >
          <Ellipsis width={17} height={17} />
        </button>
      )}
    >
      <h4 class="font-semibold">{props.actor.name}</h4>
      <dl class="mt-3 space-y-2 *:flex *:justify-between [&_dt]:text-muted-foreground">
        <div>
          <dt>Type</dt>
          <dd>{props.actor.type}</dd>
        </div>
        <div>
          <dt>Auth method</dt>
          <dd>{props.actor.method}</dd>
        </div>
        <div>
          <dt>Last active</dt>
          <dd>{props.actor.active}</dd>
        </div>
      </dl>
    </Popover>
  );
}

function moveFilterFocus(
  event: KeyboardEvent & { currentTarget: HTMLDivElement },
) {
  const items = event.currentTarget.querySelectorAll("button");
  const current = Array.from(items).indexOf(event.target as HTMLButtonElement);
  const next = focusIndex(event.key, current, items.length);
  if (next === undefined) return;
  event.preventDefault();
  items[next].focus();
}

export function ActorTable() {
  const [search, setSearch] = createSignal("", { name: "actorSearch" });
  const [type, setType] = createSignal("", { name: "actorType" });
  const matches = createMemo(
    () => {
      const query = search().trim().toLowerCase();
      const selectedType = type();
      return actors.filter(
        (actor) =>
          (!selectedType || actor.type === selectedType) &&
          actor.name.toLowerCase().includes(query),
      );
    },
    { name: "filteredActors" },
  );
  return (
    <>
      <Toolbar title="Actors" compact>
        <label class="relative min-w-0 max-[681px]:flex-1 panel-sm:w-[min(43%,230px)]">
          <Search
            class="pointer-events-none absolute top-1/2 left-3 -translate-y-1/2 text-(--dim)"
            width={16}
            height={16}
            aria-hidden="true"
          />
          <input
            class={cn(
              field,
              "w-full pr-2.5 pl-9.25 placeholder:text-(--dim) max-[681px]:text-base max-[681px]:placeholder:text-[13px]",
            )}
            type="search"
            aria-label="Search actors"
            placeholder="Search actors"
            value={search()}
            onInput={(e) => setSearch(e.currentTarget.value)}
          />
        </label>
        <Popover
          role="menu"
          align="end"
          width={198}
          ariaLabel="Actor type"
          class={cn(
            popup,
            "p-1.5 motion-safe:animate-[ix-reveal_160ms_ease-out]",
          )}
          trigger={(trigger) => (
            <button
              type="button"
              {...trigger}
              class={cn(
                field,
                "flex min-w-21.5 items-center gap-1.5 pl-2.25 font-[510] hover:bg-foreground/5 aria-expanded:bg-foreground/5 panel-sm:min-w-24 panel-sm:gap-2 panel-sm:pl-2.75",
                type() && "border-accent/50 bg-accent/12 text-accent",
              )}
              aria-label={
                type()
                  ? `Filter by actor type, ${type()}`
                  : "Filter by actor type"
              }
            >
              <ListFilter width={17} height={17} aria-hidden="true" />{" "}
              {type() || "Filter"}
            </button>
          )}
        >
          {(close) => (
            <div onKeyDown={moveFilterFocus}>
              <div class="px-2.5 py-1.5 text-xs text-muted-foreground">
                Actor type
              </div>
              {filters.map(({ name, value, icon: Icon }) => (
                <button
                  type="button"
                  role="menuitemradio"
                  aria-checked={value === type() ? "true" : "false"}
                  class={cn(
                    "flex min-h-10.5 w-full items-center gap-2.5 rounded-md px-2.5 hover:bg-foreground/5 focus-visible:outline-accent",
                    "aria-checked:bg-[#ff95221a] aria-checked:text-accent",
                  )}
                  onClick={() => {
                    setType(value);
                    close();
                  }}
                >
                  <Icon width={16} height={16} aria-hidden="true" /> {name}
                  {value === type() && (
                    <Check
                      class="ml-auto"
                      width={15}
                      height={15}
                      aria-hidden="true"
                    />
                  )}
                </button>
              ))}
            </div>
          )}
        </Popover>
      </Toolbar>
      <table
        class={cn(
          previewCard,
          "table-fixed border-separate border-spacing-0 text-left whitespace-nowrap [&_th]:font-[530]",
        )}
        aria-label="Sample actors"
      >
        <thead class="bg-foreground/3 text-[11px] text-muted-foreground panel-xs:text-xs/normal panel-sm:text-[13px]">
          <tr class="h-(--head)">
            <th class={cn(cell, "w-[51%] panel-sm:w-[33%]")}>Name</th>
            <th class={cn(cell, "w-[17%] max-[681px]:hidden")}>Type</th>
            <th class={cell}>Auth method</th>
            <th class={cn(cell, "max-[681px]:hidden")}>Last active</th>
            <th class={moreCell}>
              <span class="sr-only">Details</span>
            </th>
          </tr>
        </thead>
        <tbody class="motion-safe:animate-[ix-reveal_160ms_ease-out]">
          <For each={matches()} keyed>
            {(actor) => (
              <tr class="h-(--row) hover:bg-foreground/3 *:border-t *:border-border">
                <th class={cell} scope="row">
                  <div class={cellContent}>
                    <Show
                      when={actor.type === "Human" && actor.initials}
                      fallback={
                        <span class={serviceIcon}>
                          <Box width={17} height={17} aria-hidden="true" />
                        </span>
                      }
                    >
                      {(initials) => <Avatar initials={initials()} />}
                    </Show>
                    {actor.name}
                  </div>
                </th>
                <td class={cn(cell, "max-[681px]:hidden")}>{actor.type}</td>
                <td class={cell}>
                  <div class={cellContent}>
                    <Show
                      when={actor.method !== "API key" && actor.method}
                      fallback={
                        <KeyRound width={16} height={16} aria-hidden="true" />
                      }
                    >
                      {(method) => <Logo name={method()} size={16} />}
                    </Show>
                    {actor.method}
                  </div>
                </td>
                <td
                  class={cn(cell, "text-muted-foreground max-[681px]:hidden")}
                >
                  {actor.active}
                </td>
                <td class={moreCell}>
                  <ActorDetails actor={actor} />
                </td>
              </tr>
            )}
          </For>
        </tbody>
      </table>
      {!matches().length && (
        <div class="mt-8 text-center" role="status">
          No matching actors.{" "}
          <button
            type="button"
            class="underline underline-offset-[3px] hover:text-accent"
            onClick={() => {
              setSearch("");
              setType("");
            }}
          >
            Clear filters
          </button>
        </div>
      )}
    </>
  );
}
