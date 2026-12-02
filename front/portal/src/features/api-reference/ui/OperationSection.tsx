import { CodeBlock, cn } from "@trieoh/ui-solid";
import type { JSX } from "@solidjs/web";
import { For, Show, createEffect, createMemo, createSignal } from "solid-js";
import BoxIcon from "~icons/lucide/box";
import ChevronDownIcon from "~icons/lucide/chevron-down";
import ChevronIcon from "~icons/lucide/chevron-right";
import GlobeIcon from "~icons/lucide/globe";
import LockIcon from "~icons/lucide/lock";
import PlayIcon from "~icons/lucide/play";
import ZapIcon from "~icons/lucide/zap";
import type { ServiceId } from "@/features/catalog/services";
import {
  isPublic,
  openModel,
  operationAnchor,
  refOf,
  schemaAnchor,
  type ApiAuth,
  type ApiModel,
  type ApiOperation,
  type ApiParameter,
} from "../model";
import { Fold } from "./Fold";
import { Highlight } from "./Highlight";
import { MethodBadge } from "./MethodBadge";
import { ProblemsPanel, problemRows } from "./ProblemsPanel";
import { SchemaView, TypeText } from "./SchemaView";
import { TryPanel } from "./TryPanel";

const IN_ORDER: ApiParameter["in"][] = ["path", "query", "header", "cookie"];
type Tab = "req" | "res" | "prb" | "try";

export function AccessIcon(props: { op: ApiOperation }) {
  return (
    <Show
      when={isPublic(props.op)}
      fallback={
        <span title="Needs auth" aria-label="Needs auth" class="grid w-[18px] shrink-0 place-items-center text-muted-foreground">
          <LockIcon class="size-[15px]" />
        </span>
      }
    >
      <span title="Public: no token" aria-label="Public" class="grid w-[18px] shrink-0 place-items-center text-ok">
        <GlobeIcon class="size-[15px]" />
      </span>
    </Show>
  );
}

export function CachedBadge() {
  return (
    <span
      title="Cached until a write clears it"
      class="inline-flex h-5 shrink-0 items-center gap-[3px] rounded-[5px] bg-accent/[0.13] px-1.5 text-[11px] font-medium text-accent"
    >
      <ZapIcon class="size-[11px]" />
      cached
    </span>
  );
}

/** One endpoint: a row that opens to its card. The card is built the first time it opens. */
export function OperationSection(props: {
  op: ApiOperation;
  service: ServiceId;
  api: ApiModel;
  open: boolean;
  active: boolean;
  query: string;
  onToggle: () => void;
}) {
  // Built the first time it opens, then kept, so a closed card keeps what was typed into it.
  const [opened, setOpened] = createSignal(false, { name: "op-opened" });
  createEffect(
    () => props.open,
    (open) => {
      if (open) setOpened(true);
    },
  );
  const showBody = () => opened() || props.open;

  return (
    <article id={operationAnchor(props.op)} data-operation={props.op.id} class="scroll-mt-4 max-lg:scroll-mt-[108px]">
      <button
        type="button"
        aria-expanded={props.open ? "true" : "false"}
        aria-controls={`ob-${props.op.id}`}
        onClick={() => props.onToggle()}
        class={cn(
          "flex min-h-[46px] w-full items-center gap-3 rounded-lg px-2.5 py-2 text-left hover:bg-foreground/[0.04] max-sm:flex-wrap max-sm:gap-x-2.5 max-sm:gap-y-1 max-sm:px-3 max-sm:py-2.5",
          props.active && !props.open && "bg-foreground/5",
        )}
      >
        <AccessIcon op={props.op} />
        <span class="min-w-0 truncate font-heading text-[14px] font-semibold max-sm:whitespace-normal">
          <Highlight text={props.op.summary} query={props.query} />
        </span>
        <Show when={props.op.cache}>
          <CachedBadge />
        </Show>
        <Show when={props.op.deprecated}>
          <span class="shrink-0 text-[11px] text-warn">deprecated</span>
        </Show>
        <span class="flex min-w-0 flex-1 basis-0 items-center justify-end gap-2 max-sm:order-3 max-sm:basis-full max-sm:justify-start max-sm:pl-7">
          <MethodBadge method={props.op.method} />
          <span class="min-w-0 overflow-x-auto whitespace-nowrap py-0.5 text-right font-mono text-[12.5px] text-muted-foreground [scrollbar-width:none] max-sm:text-left">
            <Highlight text={props.op.path} query={props.query} params />
          </span>
        </span>
        <ChevronDownIcon
          class={cn(
            "size-4 shrink-0 text-muted-foreground transition-transform duration-200 max-sm:ml-auto",
            props.open && "rotate-180",
          )}
        />
      </button>
      <Fold open={props.open} id={`ob-${props.op.id}`}>
        <Show when={showBody()}>
          <Body op={props.op} service={props.service} api={props.api} />
        </Show>
      </Fold>
    </article>
  );
}

function Body(props: { op: ApiOperation; service: ServiceId; api: ApiModel }) {
  const params = () => IN_ORDER.flatMap((where) => props.op.parameters.filter((param) => param.in === where));
  const problemCount = createMemo(() => problemRows(props.op, props.service).length);
  const off = (tab: Tab) => (tab === "req" ? !params().length && !props.op.requestBody : tab === "prb" ? !problemCount() : false);
  const [tab, setTab] = createSignal<Tab>(off("req") ? "res" : "req", { name: "op-tab" });

  const tabs: { id: Tab; why?: string }[] = [
    { id: "req", why: "Takes no parameters or body" },
    { id: "res" },
    { id: "prb", why: "Answers no problems of its own" },
    { id: "try" },
  ];
  const label = (id: Tab): JSX.Element =>
    id === "req" ? (
      "Request"
    ) : id === "res" ? (
      "Response"
    ) : id === "prb" ? (
      <>
        Problems
        <span
          class={cn(
            "rounded px-[5px] font-mono text-[11px]",
            problemCount() ? "bg-warn/15 text-warn" : "bg-muted text-muted-foreground",
          )}
        >
          {problemCount()}
        </span>
      </>
    ) : (
      <>
        <PlayIcon class="size-[11px] fill-current" />
        <span>
          Try<span class="max-sm:hidden"> it</span>
        </span>
      </>
    );

  const onKey = (event: KeyboardEvent) => {
    if (!["ArrowLeft", "ArrowRight", "Home", "End"].includes(event.key)) return;
    const enabled = tabs.map((t) => t.id).filter((id) => !off(id));
    const i = enabled.indexOf(tab());
    const next =
      event.key === "Home"
        ? 0
        : event.key === "End"
          ? enabled.length - 1
          : (i + (event.key === "ArrowRight" ? 1 : -1) + enabled.length) % enabled.length;
    event.preventDefault();
    setTab(enabled[next]);
    (event.currentTarget as HTMLElement).querySelector<HTMLElement>(`[data-tab="${enabled[next]}"]`)?.focus();
  };

  const tabButton = (t: { id: Tab; why?: string }, extra: string) => (
    <button
      type="button"
      role="tab"
      data-tab={t.id}
      id={`tb-${props.op.id}-${t.id}`}
      aria-controls={`tp-${props.op.id}-${t.id}`}
      aria-selected={tab() === t.id ? "true" : "false"}
      tabindex={tab() === t.id ? 0 : -1}
      disabled={off(t.id)}
      title={off(t.id) ? t.why : undefined}
      onClick={() => setTab(t.id)}
      class={cn(
        "relative inline-flex items-center gap-1.5 whitespace-nowrap text-[13px] font-medium text-muted-foreground hover:text-foreground disabled:cursor-default disabled:opacity-40 disabled:hover:text-muted-foreground aria-selected:text-foreground",
        extra,
      )}
    >
      {label(t.id)}
    </button>
  );

  return (
    <div class="relative flex flex-col gap-3.5 pb-7 pl-10 pr-2.5 pt-1 before:absolute before:bottom-4 before:left-[18.5px] before:top-[-6px] before:w-px before:bg-border max-sm:pl-[34px] max-sm:pr-0.5 max-sm:before:left-[20.5px]">
      <Show when={props.op.description}>
        <div class="prose-doc prose-wide max-w-[68ch] text-[13.5px] leading-relaxed" innerHTML={props.op.description} />
      </Show>
      <Show when={props.op.scope}>
        <p class="text-[12.5px] text-muted-foreground">Scope {props.op.scope}</p>
      </Show>

      <div class="flex flex-col gap-3.5">
        <div
          role="tablist"
          aria-label={props.op.summary}
          onKeyDown={onKey}
          class="flex items-center gap-2 overflow-x-auto [scrollbar-width:none] max-sm:gap-1.5"
        >
          <div role="presentation" class="flex gap-0.5 rounded-[10px] border border-border bg-card p-[3px]">
            <For each={tabs.slice(0, 3)}>
              {(t) => tabButton(t, "h-[30px] rounded-[7px] px-3 aria-selected:bg-foreground/10 max-sm:px-2")}
            </For>
          </div>
          {tabButton(
            tabs[3],
            "h-[38px] rounded-[10px] border border-border bg-card px-3.5 aria-selected:border-accent/45 aria-selected:bg-accent/15 max-sm:px-[11px]",
          )}
        </div>

        <For each={tabs}>
          {(t) => (
            <Show when={tab() === t.id}>
              <div role="tabpanel" id={`tp-${props.op.id}-${t.id}`} aria-labelledby={`tb-${props.op.id}-${t.id}`} class="flex flex-col gap-4">
                {t.id === "req" ? (
                  <RequestPanel op={props.op} params={params()} />
                ) : t.id === "res" ? (
                  <ResponsePanel op={props.op} api={props.api} />
                ) : t.id === "prb" ? (
                  <ProblemsPanel op={props.op} service={props.service} />
                ) : (
                  <TryPanel op={props.op} auth={props.api.auth as ApiAuth[]} service={props.service} />
                )}
              </div>
            </Show>
          )}
        </For>
      </div>
    </div>
  );
}

function Block(props: { title: JSX.Element; children: JSX.Element }) {
  return (
    <section class="flex flex-col gap-2">
      <h4 class="flex flex-wrap items-baseline gap-2 text-[12.5px] font-medium text-muted-foreground">{props.title}</h4>
      {props.children}
    </section>
  );
}

function RequestPanel(props: { op: ApiOperation; params: ApiParameter[] }) {
  return (
    <>
      <Show when={props.params.length > 0}>
        <Block title="Parameters">
          <ul class="divide-y divide-border rounded-lg border border-border">
            <For each={props.params}>
              {(param) => (
                <li class="px-3 py-2 text-[13px]">
                  <div class="flex flex-wrap items-center gap-x-2 gap-y-1">
                    <code class="font-mono text-[12.5px] font-medium">{param.name}</code>
                    <span class="text-[11px] text-muted-foreground">{param.in}</span>
                    <TypeText node={param.schema} />
                    <Show when={param.required}>
                      <span class="text-[11px] text-warn">required</span>
                    </Show>
                  </div>
                  <Show when={param.description}>
                    <div class="prose-doc prose-wide mt-0.5 text-muted-foreground" innerHTML={param.description} />
                  </Show>
                </li>
              )}
            </For>
          </ul>
        </Block>
      </Show>
      <Show when={props.op.requestBody}>
        {(body) => (
          <Block
            title={
              <>
                Body <span class="font-mono text-[12px]">{body().contentType}</span>
                <Show when={!body().required}>
                  <span class="text-[11px]">optional</span>
                </Show>
                <Show when={refOf(body().schema)}>
                  <TypeText node={body().schema} />
                </Show>
              </>
            }
          >
            <SchemaView node={body().schema} />
          </Block>
        )}
      </Show>
    </>
  );
}

function ResponsePanel(props: { op: ApiOperation; api: ApiModel }) {
  return (
    <Show when={props.op.responses.length > 0} fallback={<p class="text-[13px] text-muted-foreground">No success response in the spec.</p>}>
      <For each={props.op.responses}>
        {(response) => {
          const ref = () => refOf(response.schema);
          const list = () => !!response.schema && !("ref" in response.schema) && response.schema.type === "array";
          const fields = () => {
            const name = ref();
            const node = name ? props.api.schemas[name] : null;
            return node && !("ref" in node) ? Object.keys(node.properties ?? {}).length : 0;
          };
          return (
            <Block
              title={
                <>
                  <span class="inline-flex h-5 items-center rounded bg-ok/15 px-1.5 font-mono text-[11px] font-medium tabular-nums text-ok">
                    {response.status}
                  </span>
                  <span class="text-foreground/85">{response.description}</span>
                  <Show when={response.contentType}>
                    <span class="font-mono text-[12px]">{response.contentType}</span>
                  </Show>
                </>
              }
            >
              <Show
                when={ref()}
                fallback={
                  <Show when={response.schema}>
                    <SchemaView node={response.schema} />
                  </Show>
                }
              >
                {(name) => (
                  <a
                    href={`#${schemaAnchor(name())}`}
                    onClick={() => openModel(name())}
                    class="flex items-center gap-3 rounded-[10px] border border-accent/40 bg-accent/[0.07] px-3.5 py-3 hover:border-accent"
                  >
                    <span class="grid size-9 shrink-0 place-items-center rounded-lg bg-accent/15 text-accent">
                      <BoxIcon class="size-[18px]" />
                    </span>
                    <span class="min-w-0">
                      <b class="block font-mono text-[15px] font-semibold">{list() ? `${name()}[]` : name()}</b>
                      <small class="text-[12px] text-muted-foreground">
                        {list() ? "A list. " : ""}
                        {fields() ? `${fields()} fields. ` : ""}Open the model
                      </small>
                    </span>
                    <ChevronIcon class="ml-auto size-4 text-muted-foreground" />
                  </a>
                )}
              </Show>
              <Show
                when={response.example}
                fallback={
                  <Show when={response.status === "204"}>
                    <p class="text-[13px] text-muted-foreground">No body.</p>
                  </Show>
                }
              >
                {(example) => <CodeBlock code={example()} filename="example.json" />}
              </Show>
            </Block>
          );
        }}
      </For>
    </Show>
  );
}
