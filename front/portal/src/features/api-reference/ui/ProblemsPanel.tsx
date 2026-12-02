import { Link } from "@tanstack/solid-router";
import { cn } from "@trieoh/ui-solid";
import { For, Show, createSignal } from "solid-js";
import ChevronIcon from "~icons/lucide/chevron-right";
import type { ServiceId } from "@/features/catalog/services";
import { exampleBody, findProblem, statusText, type ProblemDoc, type ProblemSet } from "@/features/problems/model";
import { StatusPill } from "@/features/problems/ui/ProblemList";
import { beforeHandler, type ApiOperation } from "../model";
import { Fold } from "./Fold";

export interface ProblemRow {
  problem: ProblemDoc;
  set: ProblemSet;
  /** Answered by auth or request validation, before the handler runs. */
  before: boolean;
}

/** Every problem an operation can answer, lowest status first. */
export function problemRows(op: ApiOperation, service: ServiceId): ProblemRow[] {
  const find = (slug: string) => {
    const own = findProblem(service, slug);
    if (own) return { problem: own, set: service as ProblemSet };
    const shared = findProblem("shared", slug);
    return shared ? { problem: shared, set: "shared" as ProblemSet } : null;
  };
  const before = beforeHandler(op);
  const rows = [
    ...before.map((slug) => ({ slug, before: true })),
    ...op.problems.filter((slug) => !before.includes(slug)).map((slug) => ({ slug, before: false })),
  ].flatMap(({ slug, before }) => {
    const found = find(slug);
    return found ? [{ ...found, before }] : [];
  });
  return rows.sort(
    (a, b) =>
      a.problem.status - b.problem.status ||
      Number(a.before) - Number(b.before) ||
      a.problem.slug.localeCompare(b.problem.slug),
  );
}

// What the shared problems send as `detail` when the spec gives none: the
// text of the Go error that matched (lib/go/httpserver/auth.go,
// lib/go/backend/identityx, lib/go/authz). Typed errors vary.
const KNOWN: Record<string, { bearer?: string; all?: string[]; varies?: string }> = {
  unauthenticated: {
    bearer: "this operation needs a bearer token; send it as Authorization: Bearer <token>",
    all: [
      "no authentication provided: expected X-API-Key or Authorization: Bearer <token>",
      "this operation needs an API key; send it in the X-API-Key header",
    ],
  },
  "email-not-verified": { all: ["verified email required"] },
  "insufficient-role": { all: ["your role here doesn't allow this operation; ask an admin or the owner for a higher role"] },
  "api-keys-not-accepted": { all: ["this service doesn't accept API keys; send a bearer token from IdentityX instead"] },
  "not-found": { all: ["not found"], varies: "or names what's missing, like “event not found”" },
  validation: { varies: "names what's wrong; errors lists each field" },
  "invalid-token": {
    varies: "says what's wrong with the token: it doesn't parse, its signature or issuer is wrong, or it isn't valid yet",
  },
  "token-expired": { varies: "says when the token expired" },
};

function detailsOf(problem: ProblemDoc, op: ApiOperation): { list: string[]; varies?: string } {
  if (problem.detail) return { list: [problem.detail] };
  const known = KNOWN[problem.slug];
  if (!known) return { list: [], varies: "the text of the error that matched" };
  const list = known.bearer && op.auth.includes("bearerAuth") ? [known.bearer] : (known.all ?? []);
  return { list, varies: known.varies };
}

/** The Problems tab: grouped by status, each row opening in place. */
export function ProblemsPanel(props: { op: ApiOperation; service: ServiceId }) {
  const rows = () => problemRows(props.op, props.service);
  const groups = () => {
    const by = new Map<number, ProblemRow[]>();
    for (const row of rows()) by.set(row.problem.status, [...(by.get(row.problem.status) ?? []), row]);
    return [...by.entries()].map(([status, list]) => ({ status, list }));
  };
  return (
    <div class="flex flex-col gap-3.5">
      <For each={groups()}>
        {(group) => (
          <section>
            <h4 class="mb-1.5 flex items-center gap-2 text-[12px] font-medium text-muted-foreground">
              <StatusPill status={group.status} />
              {statusText(group.status)}
              <span>· {group.list.length}</span>
            </h4>
            <ul>
              <For each={group.list}>{(row) => <Row row={row} op={props.op} />}</For>
            </ul>
          </section>
        )}
      </For>
    </div>
  );
}

function Row(props: { row: ProblemRow; op: ApiOperation }) {
  const [open, setOpen] = createSignal(false, { name: "problem-row-open" });
  const [copied, setCopied] = createSignal(false, { name: "problem-row-copied" });
  const problem = () => props.row.problem;
  const details = () => detailsOf(problem(), props.op);
  const copy = () => {
    const body = JSON.parse(exampleBody(problem())) as Record<string, unknown>;
    body.detail = details().list[0] ?? problem().description ?? problem().title;
    navigator.clipboard?.writeText(JSON.stringify(body, null, 2)).catch(() => {});
    setCopied(true);
    setTimeout(() => setCopied(false), 1200);
  };

  return (
    <li>
      <button
        type="button"
        aria-expanded={open() ? "true" : "false"}
        onClick={() => setOpen(!open())}
        class="flex min-h-10 w-full min-w-0 items-center gap-2 rounded-md px-2 py-1.5 text-left hover:bg-foreground/[0.04]"
      >
        <ChevronIcon class={cn("size-3.5 shrink-0 text-muted-foreground transition-transform", open() && "rotate-90")} />
        <span class="min-w-0 truncate font-mono text-[13px] font-medium">{problem().slug}</span>
        <Show when={props.row.before}>
          <span
            title="Answered before the handler runs, by auth or request validation"
            class="inline-flex h-5 shrink-0 items-center whitespace-nowrap rounded border border-border px-1.5 text-[11px] font-medium text-muted-foreground"
          >
            before handler
          </span>
        </Show>
      </button>
      <Fold open={open()}>
        <div class="ml-[30px] mr-2 flex flex-col gap-2.5 border-t border-border pb-3.5 pt-2.5 max-sm:ml-2">
          <dl class="grid grid-cols-[max-content_minmax(0,1fr)] gap-x-4 gap-y-1.5 text-[13px] leading-normal">
            <dt class="text-muted-foreground">title</dt>
            <dd class="[overflow-wrap:anywhere]">{problem().title}</dd>
            <dt class="text-muted-foreground">detail</dt>
            <dd class="[overflow-wrap:anywhere]">
              <Show
                when={details().list.length}
                fallback={<span class="text-muted-foreground">Varies: {details().varies}</span>}
              >
                <ul class="flex flex-col gap-0.5">
                  <For each={details().list}>{(text) => <li class="font-mono text-[12.5px]">{text}</li>}</For>
                </ul>
                <Show when={details().varies}>
                  <div class="text-muted-foreground">{details().varies}</div>
                </Show>
              </Show>
            </dd>
            <Show when={problem().description}>
              <dt class="text-muted-foreground">means</dt>
              <dd class="[overflow-wrap:anywhere]">{problem().description}</dd>
            </Show>
            <dt class="text-muted-foreground">type</dt>
            <dd class="font-mono text-[12.5px] [overflow-wrap:anywhere]">{`{API_URL}/problems/${problem().slug}`}</dd>
          </dl>
          <div class="flex gap-3.5 text-[12px] font-medium text-accent">
            <Link
              to="/problems/$set/$slug"
              params={{ set: props.row.set, slug: problem().slug }}
              class="hover:underline"
            >
              Problem page
            </Link>
            <button type="button" onClick={copy} class="hover:underline">
              {copied() ? "Copied" : "Copy example JSON"}
            </button>
          </div>
        </div>
      </Fold>
    </li>
  );
}
