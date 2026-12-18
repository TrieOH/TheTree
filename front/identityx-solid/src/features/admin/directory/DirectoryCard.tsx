import { Link } from "@tanstack/solid-router";
import type { Organization, Project } from "@trieoh/identityx-api/schemas";
import { Avatar, Button, Card, CopyButton, toast } from "@trieoh/ui-solid";
import { Show } from "solid-js";
import Arrow from "~icons/lucide/arrow-up-right";
import Calendar from "~icons/lucide/calendar-days";
import Verified from "~icons/lucide/badge-check";
import Globe from "~icons/lucide/globe";
import Plus from "~icons/lucide/plus";
import fingerprint from "@/features/home/fingerprint.svg?url";
import { date } from "../shell/Records";
import "./directory.css";

export function Contour(props: { path: string }) {
  return (
    <div
      aria-hidden="true"
      class="pointer-events-none absolute inset-x-0 top-0 -z-10 h-16 text-(--ink) opacity-35 mask-[radial-gradient(ellipse_55%_95%_at_100%_0%,black,transparent)]"
    >
      <svg viewBox="0 0 320 118" preserveAspectRatio="none" class="size-full">
        <path
          d={props.path}
          stroke="currentColor"
          fill="none"
          stroke-width="1.1"
        />
      </svg>
    </div>
  );
}

export type Entry = Organization | Project;
export function slug(item: Entry) {
  return "slug" in item ? item.slug : item.brand_slug;
}

// Stable across filtering, sorting and project renames. Each pattern uses a
// single compound path, irrespective of the number of contour lines.
function artworkSeed(id: string) {
  let seed = 0;
  for (const letter of id)
    seed = (Math.imul(seed, 31) + letter.charCodeAt(0)) >>> 0;
  return seed;
}

function hueFor(seed: number) {
  return [257, 172, 302, 28, 207, 340, 85][seed % 7];
}

export function artwork(id: string) {
  const seed = artworkSeed(id);
  const hue = hueFor(seed);
  const crest = 108 + (seed % 84);
  const offset = seed % 52;
  const bend = ((seed >>> 8) % 90) - 45;
  const d = Array.from({ length: 27 }, (_, i) => {
    const y = 12 + i * 3.9;
    return `M0 ${y} C${crest} ${y + offset} ${crest - 20} ${-108 + i * 7 + bend} 320 ${y - 62 + offset - bend}`;
  }).join("");
  return { hue, d };
}

export const directoryCardLayout =
  "grid min-w-0 grid-rows-[minmax(4rem,1fr)_minmax(2.5rem,auto)] overflow-hidden";
export const directoryCardFooter =
  "mx-4 flex items-center justify-between gap-2 border-t border-border text-xs text-muted-foreground";

export function NewEntryCard(props: {
  kind: "organization" | "project" | "member";
  onClick: () => void;
}) {
  const member = () => props.kind === "member";
  const label = () => (member() ? "Add member" : `New ${props.kind}`);
  return (
    <Button
      variant="outline"
      aria-label={label()}
      class="group relative isolate h-auto min-h-26.5 min-w-0 justify-start gap-3 overflow-hidden rounded-xl border-2 border-dashed border-accent/40 bg-card/40 bg-radial-[at_90%_0%] from-accent/13 to-transparent to-80% px-4 py-2 text-left whitespace-normal text-foreground hover:border-accent hover:bg-card"
      onClick={props.onClick}
    >
      <img
        src={fingerprint}
        alt=""
        class="pointer-events-none absolute -right-7 top-1/2 -z-10 w-36 -translate-y-1/2 rotate-22 opacity-20 motion-safe:transition-all motion-safe:duration-500 group-hover:opacity-40 motion-safe:group-hover:rotate-12 sm:-right-10 sm:top-1/2 sm:w-52"
      />
      <span class="grid size-10 shrink-0 place-items-center rounded-full bg-accent text-accent-foreground shadow-sm motion-safe:transition-transform motion-safe:duration-200 group-hover:scale-110">
        <Plus class="size-5" />
      </span>
      <span class="flex min-w-0 flex-1 flex-col gap-0.5 wrap-break-word">
        <span class="font-heading text-base font-semibold tracking-tight sm:text-lg">
          {label()}
        </span>
        <span class="text-xs font-normal leading-snug text-pretty text-muted-foreground sm:text-[13px]">
          {member()
            ? "Grant access to this organization"
            : props.kind === "organization"
              ? "Group projects and manage team access"
              : "Connect an app to IdentityX"}
        </span>
      </span>
    </Button>
  );
}

export function renderEntryCard(item: Entry, organizationId?: string) {
  const org = "slug" in item;
  const link = org
    ? {
      to: "/admin/$organizationID" as const,
      params: { organizationID: item.id },
    }
    : {
      to: "/admin/projects/$projectID" as const,
      params: { projectID: item.id },
      search: { org: organizationId },
    };
  const pattern = artwork(item.id);
  const domain = org ? null : item.domain;
  const verified = !org && !!item.domain_verified_at;
  return (
    <Card
      class={
        directoryCardLayout +
        " transition-[border-color,box-shadow] duration-180 hover:border-input focus-within:border-input hover:shadow-md focus-within:shadow-md relative isolate rounded-xl"
      }
    >
      <Link
        {...link}
        class="ix-entry-main group/entry after:absolute after:inset-0 focus-visible:rounded-xl focus-visible:-outline-offset-3 flex min-w-0 items-center gap-3 px-4 py-2"
        style={{ "--hue": pattern.hue }}
        aria-label={item.name}
      >
        <Contour path={pattern.d} />
        <Avatar
          name={item.name}
          class="ix-monogram size-9 shrink-0 rounded-md font-heading text-base tracking-tight"
        />
        <div class="min-w-0 flex-1">
          <div class="flex flex-col gap-0.5">
            <h2
              class="min-w-0 truncate font-heading text-base font-semibold leading-tight tracking-[-0.035em]"
              title={item.name}
            >
              {item.name}
            </h2>
            <Show when={!domain}>
              <span
                class="truncate font-mono text-[11px] text-muted-foreground"
                title={slug(item)}
              >
                @{slug(item)}
              </span>
            </Show>
          </div>
          <Show when={domain}>
            <div class="flex min-w-0 items-center gap-1.5 text-xs text-muted-foreground">
              <span title={verified ? "Verified domain" : "Unverified domain"}>
                {verified ? (
                  <Verified class="size-4 text-emerald-400 light:text-emerald-700" />
                ) : (
                  <Globe class="size-3.5" />
                )}
              </span>
              <span class="truncate" title={domain ?? undefined}>
                {domain}
              </span>
            </div>
          </Show>
        </div>
        <span class="relative bg-card/86 transition-[color,transform] group-hover/entry:text-(--ink) group-focus-visible/entry:text-(--ink) motion-safe:group-hover/entry:translate-x-px motion-safe:group-hover/entry:-translate-y-px grid size-8 shrink-0 place-items-center rounded-full text-muted-foreground">
          <Arrow class="size-4.25" aria-hidden="true" />
        </span>
      </Link>
      <div class={directoryCardFooter}>
        <span class="flex items-center gap-2">
          <Calendar class="size-3.5" aria-hidden="true" />
          <span>
            <span class="sr-only">Created </span>
            {date(item.created_at)}
          </span>
        </span>
        <div class="flex items-center gap-1 font-mono text-[11px]">
          <span title={item.id}>
            {item.id.length > 12
              ? item.id.slice(0, 6) + "…" + item.id.slice(-4)
              : item.id}
          </span>
          <CopyButton
            class="relative -mr-2 size-8 bg-transparent hover:bg-transparent active:bg-transparent hover:text-accent"
            label={"Copy " + (org ? "organization" : "project") + " ID"}
            copiedLabel="Copied"
            text={item.id}
            onCopied={() =>
              toast.success((org ? "Organization" : "Project") + " ID copied")
            }
            onError={() => toast.error("Could not copy the ID.")}
          />
        </div>
      </div>
    </Card>
  );
}
