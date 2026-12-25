import { Button, cn, toast } from "@trieoh/ui-solid";
import { For, Show, createMemo } from "solid-js";
import ClipboardPaste from "~icons/lucide/clipboard-paste";
import X from "~icons/lucide/x";
import { credentialPieces, type PieceKind } from "../model/credential";

/** The parts of a token keep these colors wherever they show up. */
export const pieceColor: Record<PieceKind, string> = {
  plain: "text-muted-foreground",
  header: "text-[oklch(0.85_0.13_70)] light:text-orange-800",
  payload: "text-[oklch(0.8_0.1_260)] light:text-blue-800",
  signature: "text-[oklch(0.8_0.1_155)] light:text-emerald-800",
  secret: "text-muted-foreground",
};

// The text and the colors under it only line up with the very same metrics.
const metrics =
  "m-0 min-h-52 w-full p-4 font-mono text-base leading-6 break-all whitespace-pre-wrap sm:text-[13px]";

export function CredentialField(props: {
  value: string;
  onChange: (value: string) => void;
}) {
  const pieces = createMemo(() => credentialPieces(props.value));
  let field!: HTMLTextAreaElement;

  async function paste() {
    try {
      props.onChange(await navigator.clipboard.readText());
    } catch {
      field.focus();
      toast.error("Could not read the clipboard. Paste it in the field.");
    }
  }

  return (
    <div class="overflow-hidden rounded-2xl border border-border bg-card focus-within:border-accent/70">
      <div class="flex h-12 items-center justify-between gap-2 border-b border-border pr-2 pl-4">
        <label
          for="credential"
          class="font-heading text-sm font-semibold tracking-tight"
        >
          Token or API key
        </label>
        <Show
          when={props.value}
          fallback={
            <Button type="button" variant="ghost" size="sm" onClick={paste}>
              <ClipboardPaste class="size-3.5" aria-hidden="true" />
              Paste
            </Button>
          }
        >
          <Button
            type="button"
            variant="ghost"
            size="sm"
            onClick={() => {
              props.onChange("");
              field.focus();
            }}
          >
            <X class="size-3.5" aria-hidden="true" />
            Clear
          </Button>
        </Show>
      </div>
      {/* A long token scrolls here, so the answer below stays in reach on a phone. */}
      <div class="ph-no-capture max-h-60 overflow-y-auto bg-background/50 lg:max-h-[62svh]">
        <div class="relative">
          <pre aria-hidden="true" class={cn(metrics, "pointer-events-none")}>
            <For each={pieces()}>
              {(piece) => (
                <span class={pieceColor[piece.kind]}>{piece.text}</span>
              )}
            </For>
            {"\n"}
          </pre>
          <textarea
            ref={(element) => {
              field = element;
            }}
            id="credential"
            name="credential"
            spellcheck={false}
            autocapitalize="off"
            autocomplete="off"
            placeholder="eyJhbGciOiJFZERTQSIs…"
            value={props.value}
            onInput={(event) => props.onChange(event.currentTarget.value)}
            class={cn(
              metrics,
              "absolute inset-0 h-full resize-none overflow-hidden bg-transparent text-transparent caret-foreground outline-none placeholder:text-muted-foreground/60 selection:bg-accent/25",
            )}
          />
        </div>
      </div>
    </div>
  );
}
