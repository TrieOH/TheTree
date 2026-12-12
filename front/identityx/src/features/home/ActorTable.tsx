import { Popover } from "@base-ui/react/popover";
import {
  Box,
  Ellipsis,
  KeyRound,
  ListFilter,
  Search,
  UserRound,
  Users,
} from "lucide-react";
import { useState } from "react";
import { cn } from "@/shared/lib/utils";
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuGroup,
  DropdownMenuLabel,
  DropdownMenuRadioGroup,
  DropdownMenuRadioItem,
  DropdownMenuTrigger,
} from "@/shared/ui/shadcn/dropdown-menu";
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
  "scheme-dark rounded-[11px] border border-[#ffffff2e] bg-[#1c2029] font-['IdentityX_Geist',sans-serif] text-sm/[normal] tracking-[-0.016em] text-[#f1f3f7] shadow-[0_10px_30px_#0008]";
const cell = "px-1 panel-xs:px-[7px] panel-sm:px-[9px] panel-lg:px-3.5";
const moreCell = "w-10 panel-sm:w-13 panel-sm:pr-2";
const cellContent =
  "flex items-center gap-1 panel-xs:gap-[7px] panel-sm:gap-2.5";

function ActorDetails({ actor }: { actor: Actor }) {
  return (
    <Popover.Root>
      <Popover.Trigger
        className={cn(previewButton, "grid w-10 place-items-center")}
        aria-label={`Details for ${actor.name}`}
      >
        <Ellipsis size={17} />
      </Popover.Trigger>
      <Popover.Portal>
        <Popover.Positioner align="end" sideOffset={4} className="z-50">
          <Popover.Popup
            className={cn(
              popup,
              "w-55.5 p-4 motion-safe:animate-[ix-reveal_160ms_ease-out]",
            )}
          >
            <Popover.Title className="font-semibold">
              {actor.name}
            </Popover.Title>
            <dl className="mt-3 space-y-2 *:flex *:justify-between [&_dt]:text-[#bbc0cb]">
              <div>
                <dt>Type</dt>
                <dd>{actor.type}</dd>
              </div>
              <div>
                <dt>Auth method</dt>
                <dd>{actor.method}</dd>
              </div>
              <div>
                <dt>Last active</dt>
                <dd>{actor.active}</dd>
              </div>
            </dl>
          </Popover.Popup>
        </Popover.Positioner>
      </Popover.Portal>
    </Popover.Root>
  );
}

export function ActorTable() {
  const [search, setSearch] = useState("");
  const [type, setType] = useState("");
  const matches = actors.filter(
    (actor) =>
      (!type || actor.type === type) &&
      actor.name.toLowerCase().includes(search.trim().toLowerCase()),
  );
  return (
    <>
      <Toolbar title="Actors" compact>
        <label className="relative min-w-0 max-[681px]:flex-1 panel-sm:w-[min(43%,230px)]">
          <Search
            className="pointer-events-none absolute top-1/2 left-3 -translate-y-1/2 text-(--dim)"
            size={16}
            aria-hidden
          />
          <input
            className={cn(
              field,
              "w-full pr-2.5 pl-9.25 placeholder:text-(--dim) max-[681px]:text-base max-[681px]:placeholder:text-[13px]",
            )}
            type="search"
            aria-label="Search actors"
            placeholder="Search actors"
            value={search}
            onChange={(e) => setSearch(e.target.value)}
          />
        </label>
        <DropdownMenu modal={false}>
          <DropdownMenuTrigger
            className={cn(
              field,
              "flex min-w-21.5 items-center gap-1.5 pl-2.25 font-[510] hover:bg-white/5 data-popup-open:bg-white/5 panel-sm:min-w-24 panel-sm:gap-2 panel-sm:pl-2.75",
              type && "border-accent/50 bg-accent/12 text-accent",
            )}
            aria-label={
              type ? `Filter by actor type, ${type}` : "Filter by actor type"
            }
          >
            <ListFilter size={17} aria-hidden /> {type || "Filter"}
          </DropdownMenuTrigger>
          <DropdownMenuContent
            align="end"
            sideOffset={7}
            className={cn(popup, "w-49.5 p-1.5 motion-reduce:animate-none")}
          >
            <DropdownMenuGroup>
              <DropdownMenuLabel className="px-2.5 py-1.5 text-[#bbc0cb]">
                Actor type
              </DropdownMenuLabel>
              <DropdownMenuRadioGroup value={type} onValueChange={setType}>
                {filters.map(({ name, value, icon: Icon }) => (
                  <DropdownMenuRadioItem
                    className={cn(
                      "min-h-10.5 cursor-pointer gap-2.5 rounded-md pl-2.5",
                      "focus:bg-white/5 focus:text-white focus:**:text-inherit",
                      "focus-visible:outline-2 focus-visible:-outline-offset-2 focus-visible:outline-accent",
                      "data-highlighted:bg-white/5 data-highlighted:text-white",
                      "data-checked:bg-[#ff95221a] data-checked:text-accent",
                    )}
                    key={name}
                    value={value}
                    closeOnClick
                  >
                    <Icon />
                    {name}
                  </DropdownMenuRadioItem>
                ))}
              </DropdownMenuRadioGroup>
            </DropdownMenuGroup>
          </DropdownMenuContent>
        </DropdownMenu>
      </Toolbar>
      <table
        className={cn(
          previewCard,
          "table-fixed border-separate border-spacing-0 text-left whitespace-nowrap [&_th]:font-[530]",
        )}
        aria-label="Sample actors"
      >
        <thead className="bg-[#ffffff08] text-[11px] text-muted-foreground panel-xs:text-xs/normal panel-sm:text-[13px]">
          <tr className="h-(--head)">
            <th className={cn(cell, "w-[51%] panel-sm:w-[33%]")}>Name</th>
            <th className={cn(cell, "w-[17%] max-[681px]:hidden")}>Type</th>
            <th className={cell}>Auth method</th>
            <th className={cn(cell, "max-[681px]:hidden")}>Last active</th>
            <th className={moreCell}>
              <span className="sr-only">Details</span>
            </th>
          </tr>
        </thead>
        <tbody
          key={type}
          className="motion-safe:animate-[ix-reveal_160ms_ease-out]"
        >
          {matches.map((actor) => (
            <tr
              key={actor.name}
              className="h-(--row) hover:bg-[#ffffff08] *:border-t *:border-border"
            >
              <th className={cell} scope="row">
                <div className={cellContent}>
                  {actor.type === "Human" ? (
                    <Avatar initials={actor.initials} />
                  ) : (
                    <span className={serviceIcon}>
                      <Box size={17} aria-hidden />
                    </span>
                  )}
                  {actor.name}
                </div>
              </th>
              <td className={cn(cell, "max-[681px]:hidden")}>{actor.type}</td>
              <td className={cell}>
                <div className={cellContent}>
                  {actor.method === "API key" ? (
                    <KeyRound size={16} aria-hidden />
                  ) : (
                    <Logo name={actor.method} size={16} />
                  )}
                  {actor.method}
                </div>
              </td>
              <td
                className={cn(cell, "text-muted-foreground max-[681px]:hidden")}
              >
                {actor.active}
              </td>
              <td className={moreCell}>
                <ActorDetails actor={actor} />
              </td>
            </tr>
          ))}
        </tbody>
      </table>
      {!matches.length && (
        <div className="mt-8 text-center" role="status">
          No matching actors.{" "}
          <button
            type="button"
            className="underline underline-offset-[3px] hover:text-accent"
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
