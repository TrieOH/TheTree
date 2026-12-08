import { Link } from "@tanstack/solid-router";
import type { EditionI } from "@/features/editions/model";
import { resolveStorageUrl } from "@/shared/lib/storage-url";
import CalendarIcon from "~icons/lucide/calendar";
import MapPinIcon from "~icons/lucide/map-pin";
import ArrowRightIcon from "~icons/lucide/arrow-right";
import type { JSX } from "@solidjs/web";
import { cn } from "@trieoh/ui-solid";

const Calendar = CalendarIcon as unknown as () => JSX.Element;
const MapPin = MapPinIcon as unknown as () => JSX.Element;
const ArrowRight = ArrowRightIcon as unknown as () => JSX.Element;

export function EditionSummaryCard(props: { edition: EditionI; eventSlug: string }) {
  const status = () => {
    const now = Date.now();
    if (new Date(props.edition.ends_at).getTime() < now) return "closed";
    if (new Date(props.edition.starts_at).getTime() <= now) return "active";
    return "future";
  };
  const date = () => new Intl.DateTimeFormat("pt-BR", {
    day: "numeric", month: "short", year: "numeric",
  }).formatRange(new Date(props.edition.starts_at), new Date(props.edition.ends_at));
  const bannerOrLogo = () =>
    resolveStorageUrl(props.edition.banner_url ?? props.edition.logo_url ?? "");

  return (
    <Link to="/events/$slug" params={{ slug: props.eventSlug }} search={{ edition: props.edition.id }} class="group flex min-w-0 flex-1 overflow-hidden rounded-xl border border-border/60 bg-card transition-all duration-200 hover:border-primary/50 hover:shadow-md focus-visible:outline-2 focus-visible:outline-primary">
      <div class="relative w-16 shrink-0 overflow-hidden bg-primary text-primary-foreground sm:w-28">
        {bannerOrLogo() ? (
          <img
            src={bannerOrLogo()}
            alt={props.edition.name}
            loading="lazy"
            decoding="async"
            class="h-full w-full object-cover transition-transform duration-300 group-hover:scale-105"
          />
        ) : (
          <div class="flex h-full items-center justify-center relative overflow-hidden">
            <span aria-hidden="true" class="absolute -right-8 -top-8 size-24 rounded-full border-[16px] border-current opacity-10" />
            <span class="text-xl font-semibold tracking-tighter sm:text-3xl text-primary-foreground">
              {new Date(props.edition.starts_at).getFullYear()}
            </span>
          </div>
        )}
      </div>
      <div class="flex min-w-0 flex-1 flex-col justify-between p-3 sm:p-4">
        <div class="flex flex-col items-start gap-2 sm:flex-row sm:justify-between">
          <h3 class="wrap-break-word text-sm font-semibold leading-snug sm:line-clamp-2 sm:text-base">
            {props.edition.name}
          </h3>
          <span
            class={cn(
              "inline-block shrink-0 rounded px-1.5 py-0.5 text-[9px] font-bold tracking-wide sm:text-[10px]",
              status() === "closed" && "bg-slate-100 text-slate-600 dark:bg-slate-800 dark:text-slate-400",
              status() === "active" && "bg-amber-100 text-amber-700 dark:bg-amber-950/40 dark:text-amber-400",
              status() === "future" && "bg-blue-100 text-blue-700 dark:bg-blue-950/40 dark:text-blue-400",
            )}
          >
            {status() === "closed"
              ? "ENCERRADA"
              : status() === "active"
                ? "EM ANDAMENTO"
                : "EM BREVE"}
          </span>
        </div>
        <div class="mt-3 flex flex-col items-start gap-2 text-muted-foreground sm:mt-2 sm:flex-row sm:flex-wrap sm:gap-x-3 sm:gap-y-1">
          <span class="flex items-start gap-1.5">
            <span class="mt-0.5 size-3.5 shrink-0 [&>svg]:size-3.5">
              <Calendar />
            </span>
            <span class="text-[11px] sm:text-xs">{date()}</span>
          </span>
          {props.edition.location_name && (
            <span class="flex min-w-0 items-start gap-1.5">
              <span class="mt-0.5 size-3.5 shrink-0 [&>svg]:size-3.5">
                <MapPin />
              </span>
              <span class="wrap-break-word text-[11px] leading-relaxed sm:max-w-35 sm:truncate sm:text-xs">
                {props.edition.location_name}
              </span>
            </span>
          )}
        </div>
        <span class="mt-3 inline-flex items-center gap-1.5 text-xs font-semibold text-primary">
          Ver edição
          <span aria-hidden="true" class="[&>svg]:size-3.5"><ArrowRight /></span>
        </span>
      </div>
    </Link>
  );
}
