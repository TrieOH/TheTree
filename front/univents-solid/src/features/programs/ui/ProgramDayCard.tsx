import type {
  MyTicket,
  Program,
  ProgramOccurrence,
  ProgramParticipationStatus,
} from "@trieoh/univents-api/schemas";
import { buttonVariants, cn } from "@trieoh/ui-solid";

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
      {items().map(({ program, occurrence }) => (
        <li class="flex items-center gap-3 px-3 py-3 sm:gap-5 sm:px-5 sm:py-4">
          <div class="w-12 shrink-0 text-xs tabular-nums text-muted-foreground sm:w-28 sm:text-sm">
            <span class="block font-medium text-foreground sm:inline">
              {time(occurrence.starts_at)}
            </span>
            <span class="hidden sm:inline"> – </span>
            <span class="block sm:inline">{time(occurrence.ends_at)}</span>
          </div>
          <div class="min-w-0 flex-1">
            <h4 class="text-sm font-semibold leading-snug text-card-foreground sm:text-[15px]">
              {program.name}
            </h4>
            <p
              class={`mt-0.5 text-xs text-muted-foreground ${props.showFullDescription ? "" : "line-clamp-1"}`}
            >
              {program.kind === "checkpoint" ? "Checkpoint" : "Atividade"}
              {program.description ? ` · ${program.description}` : ""}
            </p>
          </div>
          {program.kind === "activity" ? (
            <RegistrationButton
              program={program}
              occurrenceId={occurrence.id}
              registration={props.registration}
            />
          ) : (
            <span class="hidden shrink-0 text-xs text-muted-foreground sm:block">
              Sem inscrição
            </span>
          )}
        </li>
      ))}
    </ul>
  );
}

function RegistrationButton(props: {
  program: Program;
  occurrenceId: string;
  registration: ProgramDayCardProps["registration"];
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
        "shrink-0 text-xs",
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
