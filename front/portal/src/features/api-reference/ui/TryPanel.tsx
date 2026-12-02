import { CodeBlock, cn } from "@trieoh/ui-solid";
import { For, Show, createMemo, createSignal, onSettled } from "solid-js";
import GlobeIcon from "~icons/lucide/globe";
import PlayIcon from "~icons/lucide/play";
import XIcon from "~icons/lucide/x";
import type { ServiceId } from "@/features/catalog/services";
import { statusText } from "@/features/problems/model";
import type { ApiAuth, ApiOperation } from "../model";
import { authFor, buildRequest, sendCheck, toFetch, type TryValues } from "../try/request";
import { LANGUAGES, snippet, type LanguageId } from "../try/snippets";
import { tryState } from "../try/state";
import { resetVars, resolveVars, setVars, unknownVar, varsOf } from "../try/vars";
import { MethodBadge } from "./MethodBadge";

const [language, setLanguage] = createSignal<LanguageId>("curl", { name: "try-language" });

const input =
  "h-8 w-full rounded-md border border-border bg-background px-2 font-mono text-[12px] outline-none placeholder:text-muted-foreground/60 focus:border-ring";
const label = "mb-1 flex items-baseline gap-1.5 text-[11.5px] text-muted-foreground";

interface Result {
  status: number | null;
  statusText: string;
  ms: number;
  body: string;
}

function pretty(text: string): string {
  try {
    return JSON.stringify(JSON.parse(text), null, 2);
  } catch {
    return text;
  }
}

const rowsFor = (text: string) => Math.max(2, text.split("\n").length);

/**
 * The Try it tab: an address bar to send from, the endpoint's inputs, and the
 * request as code or the response. Nothing is sent until Send is pressed.
 */
export function TryPanel(props: { op: ApiOperation; auth: readonly ApiAuth[]; service: ServiceId }) {
  const [result, setResult] = createSignal<Result | null>(null, { name: "try-result" });
  const [sending, setSending] = createSignal(false, { name: "try-sending" });
  const [out, setOut] = createSignal<"code" | "res">("code", { name: "try-out" });
  const [varsOpen, setVarsOpen] = createSignal(false, { name: "try-vars-open" });

  const vars = () => varsOf(props.service);
  const bodyText = () => tryState.body(props.op.id) ?? props.op.requestBody?.example ?? "";
  // What was typed, {{variables}} resolved.
  const values = createMemo<TryValues>(() => {
    const resolve = (text: string) => resolveVars(text, vars());
    return {
      baseUrl: resolve(tryState.baseUrl()),
      credentials: Object.fromEntries(Object.entries(tryState.credentials()).map(([k, x]) => [k, resolve(x)])),
      params: Object.fromEntries(Object.entries(tryState.params(props.op.id)).map(([k, x]) => [k, resolve(x)])),
      body: tryState.body(props.op.id) === null ? null : resolve(bodyText()),
    };
  });
  const request = createMemo(() => buildRequest(props.op, props.auth, values()));
  // Snippets never show a credential that was typed in.
  const shown = createMemo(() => {
    const v = values();
    const masked = Object.fromEntries(Object.entries(v.credentials).map(([k, x]) => [k, x.trim() ? "•".repeat(8) : ""]));
    return buildRequest(props.op, props.auth, { ...v, credentials: masked });
  });
  const unknown = () =>
    [tryState.baseUrl(), ...Object.values(tryState.credentials()), ...Object.values(tryState.params(props.op.id)), props.op.requestBody ? bodyText() : ""]
      .map((text) => unknownVar(text, vars()))
      .find(Boolean) ?? null;
  const check = createMemo(() => {
    const missing = unknown();
    if (missing) return { blocker: `{{${missing}}} isn't a variable yet: add it with the globe.`, hint: null };
    const base = sendCheck(props.op, request(), values());
    if (base.blocker === "Set the base URL to send." && /\{\{\s*API_URL\s*\}\}/.test(tryState.baseUrl()))
      return { ...base, blocker: "Set API_URL with the globe to send." };
    return base;
  });
  const scheme = () => authFor(props.op, props.auth, values());
  const fields = () => props.op.parameters.filter((param) => param.in !== "cookie");
  const hint = () => check().blocker ?? check().hint ?? "Sends from your browser. A sleeping API wakes up to answer.";

  const send = async () => {
    if (check().blocker || sending()) return;
    const { url, init } = toFetch(request());
    setSending(true);
    const started = performance.now();
    try {
      const response = await fetch(url, init);
      setResult({
        status: response.status,
        statusText: response.statusText || statusText(response.status),
        ms: Math.round(performance.now() - started),
        body: pretty(await response.text()),
      });
    } catch (error) {
      setResult({
        status: null,
        statusText: "No response",
        ms: Math.round(performance.now() - started),
        body: `${error instanceof Error ? error.message : String(error)}\n\nThe API may be down, or not allow requests from this origin (CORS).`,
      });
    } finally {
      setSending(false);
      setOut("res");
    }
  };

  // The path as it will be sent: filled parameters in the foreground.
  const pathParts = () => {
    const params = tryState.params(props.op.id);
    return props.op.path.split(/(\{[^}]+\})/).map((part) => {
      const name = part.match(/^\{(.+)\}$/)?.[1];
      if (!name) return { text: part, kind: "plain" as const };
      const value = params[name]?.trim();
      return value ? { text: encodeURIComponent(value), kind: "set" as const } : { text: part, kind: "param" as const };
    });
  };

  return (
    <form class="flex flex-col gap-3.5" onSubmit={(event) => (event.preventDefault(), send())}>
      <div class="relative">
        <div class="flex h-[42px] items-center rounded-[10px] border border-border bg-card pl-1.5 pr-1 focus-within:border-ring max-[520px]:h-auto max-[520px]:flex-wrap max-[520px]:gap-y-1 max-[520px]:px-1.5 max-[520px]:pb-2 max-[520px]:pt-1.5">
          <MethodBadge method={props.op.method} class="mr-1.5" />
          <span class="flex h-full min-w-0 flex-1 items-center max-[520px]:order-4 max-[520px]:h-[26px] max-[520px]:basis-full max-[520px]:px-1">
            <input
              aria-label="Base URL"
              placeholder="{{API_URL}}"
              value={tryState.baseUrl()}
              onInput={(event) => tryState.setBaseUrl(event.currentTarget.value)}
              style={{ width: `${Math.max(tryState.baseUrl().length, tryState.baseUrl() ? 1 : 11)}ch` }}
              autocomplete="off"
              spellcheck={false}
              class="min-w-[1ch] max-w-[60%] shrink-0 border-0 bg-transparent py-0.5 font-mono text-[12.5px] leading-6 outline-none"
            />
            <span class="min-w-0 flex-1 overflow-x-auto whitespace-nowrap py-0.5 font-mono text-[12.5px] leading-6 text-muted-foreground [scrollbar-width:none]">
              <For each={pathParts()}>
                {(part) => (
                  <span class={cn(part.kind === "param" && "text-accent", part.kind === "set" && "text-foreground")}>
                    {part.text}
                  </span>
                )}
              </For>
            </span>
          </span>
          <button
            type="button"
            aria-label="Variables"
            title="Variables"
            aria-expanded={varsOpen() ? "true" : "false"}
            onClick={() => setVarsOpen(!varsOpen())}
            class="relative mr-1 grid size-8 shrink-0 place-items-center rounded-[7px] text-muted-foreground hover:bg-foreground/[0.08] hover:text-foreground aria-expanded:bg-foreground/[0.08] aria-expanded:text-foreground max-[520px]:order-2 max-[520px]:ml-auto"
          >
            <GlobeIcon class="size-4" />
            <b class="absolute right-px top-0.5 h-[13px] min-w-[13px] rounded-full bg-muted px-[3px] font-mono text-[9px] font-semibold leading-[13px] text-foreground">
              {vars().length}
            </b>
          </button>
          <button
            type="submit"
            disabled={!!check().blocker || sending()}
            class="inline-flex h-8 shrink-0 items-center justify-center gap-[7px] rounded-[7px] bg-accent px-4 text-[13px] font-semibold text-accent-foreground disabled:cursor-not-allowed disabled:bg-muted disabled:text-muted-foreground max-[520px]:order-3"
          >
            <PlayIcon class="size-[11px] fill-current" />
            {sending() ? "Sending…" : "Send"}
          </button>
        </div>
        <Show when={varsOpen()}>
          <VarsPopover service={props.service} onClose={() => setVarsOpen(false)} />
        </Show>
      </div>

      <p class={cn("text-[12px]", check().blocker ? "text-warn" : "text-muted-foreground")}>{hint()}</p>

      <Show when={scheme() || fields().length > 0}>
        <div class="grid grid-cols-[repeat(auto-fill,minmax(200px,1fr))] gap-x-3 gap-y-2.5">
          <Show when={scheme()}>
            {(auth) => (
              <div>
                <label class={label} for={`try-auth-${props.op.id}`}>
                  {auth().header}
                  <code class="text-foreground">{auth().prefix.trim()}</code>
                </label>
                <input
                  id={`try-auth-${props.op.id}`}
                  type="password"
                  autocomplete="off"
                  class={input}
                  placeholder={auth().placeholder}
                  value={tryState.credential(auth().name)}
                  onInput={(event) => tryState.setCredential(auth().name, event.currentTarget.value)}
                />
              </div>
            )}
          </Show>
          <For each={fields()}>
            {(param) => (
              <div>
                <label class={label} for={`try-${props.op.id}-${param.name}`}>
                  <code class="text-foreground">{param.name}</code>
                  {param.in}
                  <Show when={param.required}>
                    <span class="text-[11px] text-warn">required</span>
                  </Show>
                </label>
                <input
                  id={`try-${props.op.id}-${param.name}`}
                  class={input}
                  placeholder={`<${param.name}>`}
                  autocomplete="off"
                  spellcheck={false}
                  value={tryState.params(props.op.id)[param.name] ?? ""}
                  onInput={(event) => tryState.setParam(props.op.id, param.name, event.currentTarget.value)}
                />
              </div>
            )}
          </For>
        </div>
      </Show>

      <Show when={props.op.requestBody}>
        {(body) => (
          <div>
            <label class={label} for={`try-${props.op.id}-body`}>
              Body <code class="text-foreground">{body().contentType}</code>
            </label>
            <textarea
              id={`try-${props.op.id}-body`}
              rows={rowsFor(bodyText())}
              spellcheck={false}
              class={cn(input, "h-auto resize-none overflow-hidden py-1.5 leading-relaxed")}
              value={bodyText()}
              onInput={(event) => tryState.setBody(props.op.id, event.currentTarget.value)}
            />
          </div>
        )}
      </Show>

      <div class="flex flex-col gap-1.5">
        <div role="tablist" aria-label="Output" class="flex gap-4 border-b border-border">
          <For each={[["code", "Code"], ["res", "Response"]] as const}>
            {([id, text]) => (
              <button
                type="button"
                role="tab"
                aria-selected={out() === id ? "true" : "false"}
                onClick={() => setOut(id)}
                class={cn(
                  "relative h-8 text-[12.5px] font-medium",
                  out() === id
                    ? "text-foreground after:absolute after:inset-x-0 after:-bottom-px after:h-0.5 after:rounded-full after:bg-accent"
                    : "text-muted-foreground hover:text-foreground",
                )}
              >
                {text}
              </button>
            )}
          </For>
        </div>
        <Show when={out() === "code"}>
          <div role="tabpanel">
            <div role="group" aria-label="Snippet language" class="mb-2 mt-1 flex gap-0.5">
              <For each={LANGUAGES}>
                {(lang) => (
                  <button
                    type="button"
                    aria-pressed={language() === lang.id ? "true" : "false"}
                    onClick={() => setLanguage(lang.id)}
                    class={cn(
                      "h-7 rounded-md px-2.5 text-[12px] font-medium",
                      language() === lang.id ? "bg-foreground/10 text-foreground" : "text-muted-foreground hover:text-foreground",
                    )}
                  >
                    {lang.label}
                  </button>
                )}
              </For>
            </div>
            <CodeBlock code={snippet(language(), shown())} filename={LANGUAGES.find((lang) => lang.id === language())!.filename} />
          </div>
        </Show>
        <Show when={out() === "res"}>
          <div role="tabpanel" class="pt-1">
            <Show when={result()} fallback={<p class="text-[13px] text-muted-foreground">Press Send to see the response here.</p>}>
              {(res) => (
                <div class="flex flex-col gap-2">
                  <p class="flex items-baseline gap-2 text-[12px]">
                    <span
                      class={cn(
                        "font-mono font-medium",
                        res().status === null ? "text-destructive-foreground" : res().status! < 400 ? "text-ok" : "text-warn",
                      )}
                    >
                      {res().status ?? "—"} {res().statusText}
                    </span>
                    <span class="font-mono text-muted-foreground">{res().ms} ms</span>
                  </p>
                  <CodeBlock code={res().body || "(empty body)"} filename="response" />
                </div>
              )}
            </Show>
          </div>
        </Show>
      </div>
    </form>
  );
}

/** Edit the service's variables. Saved in this browser. */
function VarsPopover(props: { service: ServiceId; onClose: () => void }) {
  let box: HTMLDivElement | undefined;
  const vars = () => varsOf(props.service);
  const edit = (index: number, at: 0 | 1, value: string) =>
    setVars(props.service, vars().map((row, i) => (i === index ? ((at ? [row[0], value] : [value, row[1]]) as [string, string]) : row)));

  onSettled(() => {
    box?.querySelector<HTMLInputElement>("[data-value]")?.focus();
    const away = (event: Event) => {
      if (box && !box.contains(event.target as Node) && !(event.target as Element).closest?.("[aria-label=Variables]")) props.onClose();
    };
    const escape = (event: KeyboardEvent) => {
      if (event.key === "Escape") props.onClose();
    };
    document.addEventListener("pointerdown", away);
    document.addEventListener("keydown", escape);
    return () => {
      document.removeEventListener("pointerdown", away);
      document.removeEventListener("keydown", escape);
    };
  });

  return (
    <div
      ref={(element) => (box = element)}
      role="dialog"
      aria-label="Variables"
      class="absolute right-0 top-[calc(100%+6px)] z-40 flex w-[min(400px,100%)] flex-col gap-2.5 rounded-xl border border-border bg-popover p-3 shadow-[0_20px_40px_-12px] shadow-black/40"
    >
      <h5 class="text-[13px] font-semibold">Variables</h5>
      <p class="text-[12px] text-muted-foreground">
        Use them as <code class="text-foreground">{"{{NAME}}"}</code> in the URL, token, parameters or body. Saved in this browser.
      </p>
      <For each={vars()} keyed={false}>
        {(row, index) => (
          <div class="grid grid-cols-[minmax(0,2fr)_minmax(0,3fr)_28px] items-center gap-1.5">
            <input
              aria-label="Name"
              placeholder="NAME"
              spellcheck={false}
              value={row()[0]}
              onInput={(event) => edit(index, 0, event.currentTarget.value)}
              class={cn(input, "h-[30px]")}
            />
            <input
              data-value
              aria-label="Value"
              placeholder="value"
              spellcheck={false}
              type={/TOKEN|SECRET|KEY/i.test(row()[0]) ? "password" : "text"}
              value={row()[1]}
              onInput={(event) => edit(index, 1, event.currentTarget.value)}
              class={cn(input, "h-[30px]")}
            />
            <button
              type="button"
              aria-label={`Remove ${row()[0]}`}
              onClick={() => setVars(props.service, vars().filter((_, i) => i !== index))}
              class="grid size-7 place-items-center rounded-md text-muted-foreground hover:bg-foreground/[0.08] hover:text-foreground"
            >
              <XIcon class="size-3.5" />
            </button>
          </div>
        )}
      </For>
      <div class="flex justify-between text-[12px] font-medium">
        <button type="button" class="text-accent" onClick={() => setVars(props.service, [...vars(), ["", ""]])}>
          Add variable
        </button>
        <button type="button" class="text-muted-foreground" onClick={() => resetVars(props.service)}>
          Reset to API_URL
        </button>
      </div>
    </div>
  );
}
