import type { JSX } from "@solidjs/web";
import { cn } from "@trieoh/ui-solid";
import { For, Match, Show, Switch } from "solid-js";
import { typeLabel, refOf } from "@/features/api-reference/model";
import { METHOD_TEXT } from "@/features/api-reference/ui/MethodBadge";
import { formatDate, isSuperseded } from "@/features/docs/adr";
import { PRIORITY_LABEL } from "@/features/issues/model";
import { issueNotes } from "@/features/issues/stats";
import { NOTE_TYPES, noteVersion } from "@/features/patch-notes/model";
import { extraDescription } from "@/features/problems/model";
import { formatIsoDay } from "@/shared/lib/time";
import { TargetLink } from "@/shared/ui/target-link";
import { answers, sends, type Entry, type EntryKind, type EntryOf, type SearchIndex } from "../entries";

/** The heart of one result, enough to often not need its page. */
export function Peek(props: { entry: Entry; best: boolean; index: SearchIndex; onFind: (text: string) => void; onOpen: () => void }) {
  const as = <K extends EntryKind>(kind: K) => (props.entry.kind === kind ? (props.entry as EntryOf<K>) : null);
  return (
    <article>
      <Show when={props.best}>
        <p class="mb-1 text-[13px] font-medium text-accent">Best match</p>
      </Show>
      <Show when={props.entry.kind !== "endpoint"}>
        <p class="text-[13px] text-muted-foreground">{props.entry.sub}</p>
      </Show>
      <Switch fallback={<Title>{props.entry.label}</Title>}>
        <Match when={as("endpoint")}>{(entry) => <Endpoint entry={entry()} index={props.index} onFind={props.onFind} />}</Match>
        <Match when={as("schema")}>{(entry) => <Schema entry={entry()} onFind={props.onFind} />}</Match>
        <Match when={as("error")}>{(entry) => <Problem entry={entry()} index={props.index} onFind={props.onFind} />}</Match>
        <Match when={as("decision")}>
          {(entry) => (
            <>
              <Title>{entry().label}</Title>
              <p>{entry().doc.meta.summary}</p>
              <p class="mt-2 text-[13px] text-muted-foreground">
                {formatDate(entry().doc.meta.date)}, {isSuperseded(entry().doc.meta) ? "replaced" : "in force"}
              </p>
            </>
          )}
        </Match>
        <Match when={as("onboarding") ?? as("incident")}>
          {(entry) => (
            <>
              <Title>{entry().label}</Title>
              <p>{entry().doc.meta.summary}</p>
            </>
          )}
        </Match>
        <Match when={as("guide")}>
          {(entry) => (
            <>
              <Title>{entry().label}</Title>
              <p>{entry().summary}</p>
            </>
          )}
        </Match>
        <Match when={as("note")}>
          {(entry) => (
            <>
              <Title>{entry().label}</Title>
              <p>{entry().note.summary}</p>
              <p class="mt-2 text-[13px] text-muted-foreground">
                {NOTE_TYPES[entry().note.type].label} in {noteVersion(entry().note)}, {formatIsoDay(entry().note.date)}
              </p>
            </>
          )}
        </Match>
        <Match when={as("issue")}>
          {(entry) => (
            <>
              <Title>{entry().label}</Title>
              <p class="text-muted-foreground">
                {PRIORITY_LABEL[entry().issue.priority]}. {issueNotes(entry().issue)}
                {entry().issue.assignee ? "" : ", nobody assigned"}.
              </p>
            </>
          )}
        </Match>
        <Match when={as("service")}>
          {(entry) => (
            <>
              <Title>{entry().label}</Title>
              <p>{entry().service.description}</p>
              <p class="mt-1 text-muted-foreground">{entry().service.role}</p>
            </>
          )}
        </Match>
      </Switch>
      <TargetLink
        target={props.entry.target}
        onClick={() => "to" in props.entry.target && props.onOpen()}
        open
        class="mt-5 inline-block rounded-md bg-foreground px-3.5 py-2 font-semibold text-background hover:opacity-90 focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-ring"
      >
        {OPEN[props.entry.kind]}
      </TargetLink>
    </article>
  );
}

const OPEN: Record<EntryKind, string> = {
  endpoint: "Open in the API viewer",
  schema: "Open in the API viewer",
  error: "Open the error",
  decision: "Read the decision",
  issue: "Open in Linear",
  onboarding: "Read it",
  guide: "Read it",
  note: "Read it",
  incident: "Read the report",
  service: "Open the service",
};

const Title = (props: { code?: boolean; children: JSX.Element }) => (
  <h2
    class={cn(
      "mb-1.5 mt-1.5 font-semibold leading-tight [overflow-wrap:anywhere]",
      props.code ? "font-mono text-[20px] tracking-[-0.05em]" : "font-heading text-[24px] tracking-[-0.035em]",
    )}
  >
    {props.children}
  </h2>
);

const Part = (props: { title: string; children: JSX.Element }) => (
  <section class="mt-4">
    <h3 class="mb-1 font-heading text-[14.5px] font-semibold">{props.title}</h3>
    {props.children}
  </section>
);

const Name = (props: { name: string; onFind: (text: string) => void }) => (
  <button type="button" onClick={() => props.onFind(props.name)} class="font-mono text-[13px] text-accent hover:underline hover:underline-offset-[3px]">
    {props.name}
  </button>
);

const rows = "divide-y divide-border border-b border-border text-[13.5px]";
const status = "w-8 shrink-0 font-mono text-[13px] tabular-nums text-destructive dark:text-destructive-foreground";

function Endpoint(props: { entry: EntryOf<"endpoint">; index: SearchIndex; onFind: (text: string) => void }) {
  const op = () => props.entry.op;
  return (
    <>
      <p class="font-mono text-[13px] [overflow-wrap:anywhere]">
        <b class={cn("mr-2 text-[12px] uppercase", METHOD_TEXT[op().method])}>{op().method}</b>
        {op().path}
      </p>
      <Title>{props.entry.label}</Title>
      {/* Our own specs, turned into HTML when the portal is built. */}
      <div class="prose-doc text-muted-foreground" innerHTML={op().description} />
      <Show when={sends(op())}>
        {(name) => (
          <Part title="Send">
            <Name name={name()} onFind={props.onFind} />
          </Part>
        )}
      </Show>
      <Show when={answers(op()).length > 0}>
        <Part title="Get back">
          <div class="flex flex-wrap gap-x-4">
            <For each={answers(op())}>{(name) => <Name name={name} onFind={props.onFind} />}</For>
          </div>
        </Part>
      </Show>
      <Show when={op().problems.length > 0}>
        <Part title="Can fail with">
          <ul class={rows}>
            <For each={op().problems}>
              {(slug) => (
                <li class="flex items-baseline gap-2.5 py-1.5">
                  <span class={status}>{props.index.error(props.entry.service, slug)?.problem.status}</span>
                  <Name name={slug} onFind={props.onFind} />
                </li>
              )}
            </For>
          </ul>
        </Part>
      </Show>
    </>
  );
}

function Schema(props: { entry: EntryOf<"schema">; onFind: (text: string) => void }) {
  const node = () => (("ref" in props.entry.node ? {} : props.entry.node) as Exclude<typeof props.entry.node, { ref: string }>);
  const fields = () => Object.entries(node().properties ?? {});
  return (
    <>
      <Title code>{props.entry.label}</Title>
      <Show when={node().description}>
        <p class="text-muted-foreground">{node().description!.replaceAll("`", "")}</p>
      </Show>
      <Show when={fields().length > 0} fallback={<p class="mt-2 font-mono text-[13px]">{typeLabel(props.entry.node)}</p>}>
        <ul class={cn(rows, "mt-3")}>
          <For each={fields()}>
            {([name, field]) => (
              <li class="flex flex-wrap items-baseline gap-x-2.5 py-1.5">
                <span class="font-mono text-[13px]">{name}</span>
                <span class="font-mono text-[12.5px] text-muted-foreground">
                  <Show when={refOf(field)} fallback={typeLabel(field)}>
                    {(ref) => (
                      <button type="button" onClick={() => props.onFind(ref())} class="text-accent hover:underline hover:underline-offset-[3px]">
                        {typeLabel(field)}
                      </button>
                    )}
                  </Show>
                </span>
                <Show when={node().required?.includes(name)}>
                  <span class="ml-auto text-[12px] text-warn">required</span>
                </Show>
              </li>
            )}
          </For>
        </ul>
      </Show>
    </>
  );
}

function Problem(props: { entry: EntryOf<"error">; index: SearchIndex; onFind: (text: string) => void }) {
  const users = () => props.index.related(props.entry).filter((entry) => entry.kind === "endpoint");
  const listed = 6;
  return (
    <>
      <Title>
        <span class="text-destructive dark:text-destructive-foreground">{props.entry.problem.status}</span> {props.entry.label}
      </Title>
      <p>{props.entry.problem.title}</p>
      <Show when={extraDescription(props.entry.problem)}>{(text) => <p class="mt-1 text-muted-foreground">{text()}</p>}</Show>
      <Show when={users().length > 0}>
        <Part title={`Answered by ${users().length} ${users().length === 1 ? "endpoint" : "endpoints"}`}>
          <ul class={rows}>
            <For each={users().slice(0, listed)}>
              {(user) => (
                <li class="flex items-baseline gap-2.5 py-1.5 font-mono text-[12.5px]">
                  <b class={cn("w-12 shrink-0 text-[11.5px] uppercase", METHOD_TEXT[user.op.method])}>{user.op.method}</b>
                  <span class="min-w-0 truncate">{user.op.path}</span>
                </li>
              )}
            </For>
          </ul>
          <Show when={users().length > listed}>
            <p class="mt-1.5 text-[13px] text-muted-foreground">And {users().length - listed} more.</p>
          </Show>
        </Part>
      </Show>
    </>
  );
}
