import { Link } from "@tanstack/solid-router";
import type { JSX } from "@solidjs/web";
import ArrowUpRightIcon from "~icons/lucide/arrow-up-right";
import MapPinIcon from "~icons/lucide/map-pin";
import { cn } from "@trieoh/ui-solid";
import type { EditionI } from "@/features/editions/model";
import { resolveStorageUrl } from "@/shared/lib/storage-url";

const ArrowUpRight = ArrowUpRightIcon as unknown as () => JSX.Element;
const MapPin = MapPinIcon as unknown as () => JSX.Element;

export function EditionArchiveCard(props: {
  edition: EditionI;
  eventSlug: string;
  featured?: boolean;
}) {
  const image = () => resolveStorageUrl(props.edition.banner_url ?? props.edition.logo_url);
  const year = () => new Date(props.edition.starts_at).getFullYear();
  const date = () => new Intl.DateTimeFormat("pt-BR", { day: "numeric", month: "short", year: "numeric" })
    .formatRange(new Date(props.edition.starts_at), new Date(props.edition.ends_at));
  const status = () => props.edition.status === "active" ? "Em andamento" : props.edition.status === "future" ? "Em breve" : "Encerrada";

  return (
    <Link
      to="/events/$slug"
      params={{ slug: props.eventSlug }}
      search={{ edition: props.edition.id }}
      class={cn(
        "group relative isolate grid min-w-0 overflow-hidden rounded-2xl border border-border bg-card transition-colors hover:border-primary/40 focus-visible:outline-2 focus-visible:outline-offset-4 focus-visible:outline-primary sm:rounded-2xl",
        props.featured ? "grid-cols-[5rem_minmax(0,1fr)] sm:grid-cols-[9rem_minmax(0,1fr)]" : "grid-cols-[4rem_minmax(0,1fr)] sm:grid-cols-[6rem_minmax(0,1fr)]",
      )}
    >
      <div class={cn(
        "relative isolate flex items-center justify-center overflow-hidden bg-primary text-primary-foreground",
        props.featured ? "p-2 sm:p-4" : "p-2 sm:p-3",
      )}>
        {image() ? (
          <>
            <img src={image()} alt="" loading="lazy" class="absolute inset-0 -z-20 size-full object-cover transition-transform duration-500 motion-safe:group-hover:scale-105" />
            <div class="absolute inset-0 -z-10 bg-linear-to-t from-black/75 via-black/30 to-black/20" />
          </>
        ) : (
          <>
            <div aria-hidden="true" class="absolute -right-16 -top-20 -z-10 size-64 rounded-full border-[40px] border-current opacity-[0.07]" />
            <div aria-hidden="true" class="absolute -bottom-44 -left-24 -z-10 size-80 rounded-full border border-current opacity-20" />
          </>
        )}
        <div>
          <p class={cn("text-[10px] font-medium uppercase tracking-[0.2em] opacity-75", !props.featured && "hidden")}>Edição</p>
          <p class={cn("font-semibold tracking-tighter", props.featured ? "text-3xl sm:text-5xl" : "text-xl sm:text-3xl")}>{year()}</p>
        </div>

      </div>
      <div class={cn("flex min-w-0 flex-col", props.featured ? "p-3 sm:p-5" : "p-3 sm:p-4")}>
        <span class={cn("mb-1 inline-flex items-center gap-1.5 self-start text-[11px] font-medium", props.edition.status === "active" ? "text-emerald-700 dark:text-emerald-400" : "text-muted-foreground")}>
          <span aria-hidden="true" class="size-1.5 rounded-full bg-current" />{status()}
        </span>
        <h3 class={cn("line-clamp-2 wrap-break-word font-semibold leading-snug tracking-tight", props.featured ? "text-lg sm:text-xl" : "text-sm sm:text-base")}>{props.edition.name}</h3>
        <p class="mt-1 text-xs leading-relaxed text-muted-foreground">{date()}</p>
        {props.featured && (props.edition.tagline || props.edition.description) && <p class="mt-2 hidden text-sm leading-relaxed text-muted-foreground sm:line-clamp-1">{props.edition.tagline || props.edition.description}</p>}
        {props.edition.location_name && <p class="mt-2 flex items-start gap-1.5 text-xs leading-relaxed text-muted-foreground sm:mt-2 sm:text-xs"><span aria-hidden="true" class="mt-0.5 shrink-0 [&>svg]:size-3.5"><MapPin /></span><span class="min-w-0 wrap-break-word">{props.edition.location_name}</span></p>}
        <div class={cn("flex items-center justify-between gap-2 text-primary", "mt-3")}>
          <span class="text-xs font-semibold">{props.edition.status === "past" ? "Explorar edição" : "Conhecer edição"}</span>
          <span aria-hidden="true" class="shrink-0 [&>svg]:size-4"><ArrowUpRight /></span>
        </div>
      </div>
    </Link>
  );
}
