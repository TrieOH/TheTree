import type {
  MyTicket,
  Program,
  ProgramOccurrence,
  ProgramParticipationStatus,
} from "@trieoh/univents-api/schemas";
import { buttonVariants, cn } from "@trieoh/ui-solid";
import { For, Show, createSignal, onSettled } from "solid-js";

const time = (value: string) =>
  new Date(value).toLocaleTimeString("pt-BR", {
    hour: "2-digit",
    minute: "2-digit",
  });

export function ProgramDayCard(props: {
  date: string;
  items: { program: Program; occurrence: ProgramOccurrence }[];
  maxItems?: number;
  showFullDescription?: boolean;
  registration: {
    authenticated: boolean;
    heldTicket: MyTicket | null;
    statuses: () => ReadonlyMap<string, ProgramParticipationStatus>;
    pending: () => string | undefined;
    toggle: (occurrenceId: string, registered: boolean) => void;
  };
}) {
  const items = () => props.items.slice(0, props.maxItems ?? props.items.length);
  return (
    <ul class="divide-y divide-border overflow-hidden rounded-xl border border-border bg-card">
      <For each={items()}>
        {({ program, occurrence }) => (
          <ProgramRow
            program={program}
            occurrence={occurrence}
            registration={props.registration}
          />
        )}
      </For>
    </ul>
  );
}

/** Descriptions can be long: two lines by default, expandable on demand. */
function ProgramRow(props: {
  program: Program;
  occurrence: ProgramOccurrence;
  registration: ProgramDayCardProps["registration"];
}) {
  const [expanded, setExpanded] = createSignal(false);
  // Measured, not guessed: the button shows only when the text is really cut.
  const [truncated, setTruncated] = createSignal(false);
  let text: HTMLParagraphElement | undefined;
  const measure = () => {
    if (text && !expanded()) setTruncated(text.scrollHeight > text.clientHeight + 1);
  };
  onSettled(() => {
    measure();
    if (!text) return;
    const observer = new ResizeObserver(measure);
    observer.observe(text);
    return () => observer.disconnect();
  });
  return (
    <li class="grid grid-cols-[3rem_minmax(0,1fr)] gap-x-3 gap-y-2 px-3 py-3 sm:grid-cols-[7rem_minmax(0,1fr)_auto] sm:items-start sm:gap-x-5 sm:px-5 sm:py-4">
      <div class="pt-0.5 text-xs tabular-nums text-muted-foreground sm:w-28 sm:text-sm">
        <span class="block font-medium text-foreground sm:inline">
          {time(props.occurrence.starts_at)}
        </span>
        <span class="hidden sm:inline"> – </span>
        <span class="block sm:inline">{time(props.occurrence.ends_at)}</span>
      </div>
      <div class="min-w-0 flex-1">
        <h4 class="wrap-break-word text-sm font-semibold leading-snug text-card-foreground sm:text-[15px]">
          {props.program.name}
        </h4>
        <p class="mt-0.5 text-xs text-muted-foreground">
          {props.program.kind === "checkpoint" ? "Checkpoint" : "Atividade"}
        </p>
        <Show when={props.program.description}>
          <p
            ref={(element) => {
              text = element;
            }}
            class={`mt-1 wrap-break-word whitespace-pre-line text-xs leading-relaxed text-muted-foreground ${expanded() ? "" : "line-clamp-2"}`}
          >
            {props.program.description}
          </p>
          <Show when={truncated() || expanded()}>
            <button
              type="button"
              aria-expanded={expanded() ? "true" : "false"}
              class="mt-1 text-xs font-medium text-primary hover:underline"
              onClick={() => setExpanded((value) => !value)}
            >
              {expanded() ? "Ver menos" : "Ver mais"}
            </button>
          </Show>
        </Show>
      </div>
      {props.program.kind === "activity" ? (
        <RegistrationButton
          program={props.program}
          occurrenceId={props.occurrence.id}
          registration={props.registration}
          class="col-start-2 sm:col-start-3 sm:row-start-1"
        />
      ) : (
        <span class="hidden text-xs text-muted-foreground sm:block">
          Sem inscrição
        </span>
      )}
    </li>
  );
}

function RegistrationButton(props: {
  program: Program;
  occurrenceId: string;
  registration: ProgramDayCardProps["registration"];
  class?: string;
}) {
  const status = () => props.registration.statuses().get(props.occurrenceId);
  const registered = () => status() === "registered";
  const pending = () => props.registration.pending() === props.occurrenceId;
  const insufficient = () =>
    props.program.min_access_level != null &&
    (props.registration.heldTicket?.ticket_type.access_level ?? -1) <
      props.program.min_access_level;
  const blocked = () =>
    props.registration.authenticated &&
    (status() === "attended" ||
      status() === "no_show" ||
      props.registration.heldTicket?.status === "pending" ||
      insufficient() ||
      props.program.staff_only);
  const label = () =>
    !props.registration.authenticated
      ? "Entrar para se inscrever"
      : !props.registration.heldTicket
        ? "Ingresso necessário"
        : status() === "attended"
          ? "Participou"
          : status() === "no_show"
            ? "Não compareceu"
            : props.registration.heldTicket.status === "pending"
              ? "Aguardando aprovação"
              : props.program.staff_only
                ? "Somente equipe"
                : insufficient()
                  ? "Nível de ingresso insuficiente"
                  : registered()
                    ? "Cancelar inscrição"
                    : "Inscrever-se";

  return (
    <button
      type="button"
      disabled={pending() || blocked()}
      class={cn(
        buttonVariants({ variant: registered() ? "ghost" : "outline", size: "sm" }),
        "h-auto min-h-8 justify-self-start whitespace-normal py-1.5 text-left text-xs sm:justify-self-end sm:whitespace-nowrap",
        props.class,
      )}
      onClick={() =>
        props.registration.toggle(props.occurrenceId, registered())
      }
    >
      {pending() ? "Salvando…" : label()}
    </button>
  );
}

type ProgramDayCardProps = Parameters<typeof ProgramDayCard>[0];
