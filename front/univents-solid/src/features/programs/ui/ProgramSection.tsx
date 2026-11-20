import type {
  MyParticipation,
  MyTicket,
  Program,
  ProgramOccurrence,
  ProgramParticipationStatus,
} from "@trieoh/univents-api/schemas";
import { Show, createSignal, untrack } from "solid-js";
import { Tabs } from "@trieoh/ui-solid";
import { useDeregisterOccurrenceMutation, useRegisterOccurrenceMutation } from "@/features/programs/api/mutations";
import { toast } from "@/shared/ui/toast";
import { ProgramDayCard } from "./ProgramDayCard";
import { Link, useNavigate } from "@tanstack/solid-router";
import ArrowRightIcon from "~icons/lucide/arrow-right";
import type { JSX } from "@solidjs/web";
import { buttonVariants } from "@trieoh/ui-solid";

const ArrowRight = ArrowRightIcon as unknown as () => JSX.Element;


export function ProgramSection(props: {
  programs: Program[];
  occurrences: ProgramOccurrence[];
  eventSlug: string;
  editionId: string;
  authenticated: boolean;
  heldTicket: MyTicket | null;
  participations: MyParticipation[];
  complete?: boolean;
}) {
  const {
    programItems,
    occurrenceItems,
    authenticated,
    heldTicket,
    participations,
    eventSlug,
    complete,
  } = untrack(() => ({
    programItems: props.programs,
    occurrenceItems: props.occurrences,
    authenticated: props.authenticated,
    heldTicket: props.heldTicket,
    participations: props.participations,
    eventSlug: props.eventSlug,
    complete: props.complete ?? false,
  }));
  const programs = new Map(
    programItems.map((program) => [program.id, program]),
  );
  const grouped = new Map<
    string,
    {
      date: string;
      items: { program: Program; occurrence: ProgramOccurrence }[];
    }
  >();
  for (const occurrence of occurrenceItems) {
    const program = programs.get(occurrence.program_id);
    if (!program) continue;
    const key = occurrence.starts_at.slice(0, 10);
    const group = grouped.get(key) ?? { date: occurrence.starts_at, items: [] };
    group.items.push({ program, occurrence });
    grouped.set(key, group);
  }
  const days = [...grouped.values()]
    .sort((a, b) => a.date.localeCompare(b.date))
    .map((day) => ({
      ...day,
      items: day.items.sort((a, b) =>
        a.occurrence.starts_at.localeCompare(b.occurrence.starts_at),
      ),
    }))
  const [statuses, setStatuses] = createSignal<
    ReadonlyMap<string, ProgramParticipationStatus>
  >(
    new Map(
      participations.map((participation) => [
        participation.occurrence_id,
        participation.status,
      ]),
    ),
  );
  const [pending, setPending] = createSignal<string>();
  const navigate = useNavigate();
  const registerMutation = useRegisterOccurrenceMutation();
  const deregisterMutation = useDeregisterOccurrenceMutation();
  const toggle = async (occurrenceId: string, registered: boolean) => {
    if (!authenticated) {
      void navigate({
        to: "/auth",
        search: { redirect: `/events/${eventSlug}` },
      });
      return;
    }
    if (!heldTicket) {
      void navigate({
        to: "/events/$slug/store",
        params: { slug: eventSlug },
        search: { tab: "tickets" },
      });
      return;
    }
    setPending(occurrenceId);
    try {
      const participation = registered
        ? await deregisterMutation.mutateAsync({ editionId: props.editionId, occurrenceId })
        : await registerMutation.mutateAsync({ editionId: props.editionId, occurrenceId });
      setStatuses((current) => {
        const next = new Map(current);
        next.set(occurrenceId, participation.status);
        return next;
      });
      toast.success(registered ? "Inscrição cancelada" : "Inscrição realizada");
    } catch {
      toast.error(
        registered
          ? "Não foi possível cancelar a inscrição"
          : "Não foi possível realizar a inscrição",
      );
    } finally {
      setPending(undefined);
    }
  };
  const registration = {
    authenticated,
    heldTicket,
    statuses,
    pending,
    toggle: (occurrenceId: string, registered: boolean) =>
      void toggle(occurrenceId, registered),
  };

  const [selected, setSelected] = createSignal(days[0]?.date.slice(0, 10) ?? "");
  const current = () =>
    days.find((day) => day.date.slice(0, 10) === selected()) ?? days[0];
  const dayLabel = (value: string) =>
    new Date(value)
      .toLocaleDateString("pt-BR", {
        weekday: "short",
        day: "numeric",
        month: "short",
      })
      .replace(/\./g, "");

  if (days.length === 0) {
    return complete ? <p class="py-10 text-center text-muted-foreground">Nenhuma atividade programada.</p> : <p class="py-10 text-center text-sm text-muted-foreground">A programação ainda não foi divulgada.</p>;
  }

  return (
    <section class="w-full py-8">
      {!complete && (
        <div class="mb-6 text-center">
          <h2 class="text-2xl font-semibold tracking-tight text-foreground sm:text-3xl">
            Programação
          </h2>
          <p class="mx-auto mt-2 max-w-xl text-sm leading-relaxed text-muted-foreground">
            Confira as atividades e checkpoints do evento.
          </p>
        </div>
      )}
      <Show when={days.length > 1}>
        <Tabs
          variant="pills"
          ariaLabel="Dia da programação"
          class="mx-auto max-w-3xl"
          value={selected()}
          onChange={setSelected}
          items={days.map((day) => ({
            id: day.date.slice(0, 10),
            label: dayLabel(day.date),
          }))}
        />
      </Show>
      <Show when={current()} keyed>
        {(day) => (
          <div class="mx-auto mt-4 max-w-3xl">
            <ProgramDayCard
              date={day.date}
              items={day.items}
              maxItems={day.items.length}
              showFullDescription={complete}
              registration={registration}
            />
          </div>
        )}
      </Show>
      {!complete && (
        <div class="mt-2 text-center">
          <Link
            class={buttonVariants({ variant: "ghost", size: "sm" })}
            to="/events/$slug/programs"
            params={{ slug: props.eventSlug }}
          >
            Programação completa
            <ArrowRight />
          </Link>
        </div>
      )}
    </section>
  );
}
