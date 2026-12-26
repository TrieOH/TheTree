import { Button, CopyButton } from "@trieoh/ui-solid";
import { createMemo, Show } from "solid-js";
import CheckCircle2 from "~icons/lucide/check-circle-2";
import CircleAlert from "~icons/lucide/circle-alert";
import WandSparkles from "~icons/lucide/wand-sparkles";
import { CodeEditor, type CodeEditorHandle } from "@/shared/ui/CodeEditor";
import { parseSchemaJson } from "../model/schema-json";
import { tokenizeJson } from "../model/tokenize-json";

export function JsonEditor(props: {
  value: string;
  disabled?: boolean;
  onInput: (value: string) => void;
}) {
  let editor: CodeEditorHandle | undefined;

  const parsed = createMemo(() => parseSchemaJson(props.value));
  const problem = () => {
    const result = parsed();
    return result.valid ? undefined : result;
  };
  const formatted = createMemo(() => {
    const result = parsed();
    return result.valid ? JSON.stringify(result.value, null, 2) : undefined;
  });

  return (
    <div>
      <div class="flex items-center justify-between gap-3 border-b border-border py-1.5 pr-2 pl-4">
        <div role="status" class="min-w-0 text-xs">
          <Show
            when={problem()}
            fallback={
              <span class="inline-flex items-center gap-1.5 text-muted-foreground">
                <CheckCircle2
                  class="size-3.5 shrink-0 text-success"
                  aria-hidden="true"
                />
                Valid JSON
              </span>
            }
          >
            {(found) => (
              <Button
                variant="link"
                size="sm"
                title="Go to this line"
                class="h-auto items-start justify-start gap-1.5 p-0 text-left text-xs font-normal whitespace-normal text-destructive"
                onClick={() => editor?.goTo(found().offset)}
              >
                <CircleAlert
                  class="mt-px size-3.5 shrink-0"
                  aria-hidden="true"
                />
                <span>
                  <span class="font-medium">Line {found().line}:</span>{" "}
                  {found().message}
                </span>
              </Button>
            )}
          </Show>
        </div>
        <div class="flex shrink-0 items-center gap-1">
          <Button
            type="button"
            size="sm"
            variant="ghost"
            class="px-2.5 text-xs text-muted-foreground hover:text-foreground"
            disabled={
              props.disabled || !formatted() || formatted() === props.value
            }
            onClick={() => editor?.replace(formatted() ?? props.value)}
          >
            <WandSparkles class="size-3.5" aria-hidden="true" />
            Format
          </Button>
          <CopyButton
            text={() => props.value}
            label="Copy JSON"
            copiedLabel="Copied"
          />
        </div>
      </div>

      <CodeEditor
        ref={(handle) => {
          editor = handle;
        }}
        name="schema_json"
        label="Profile schema in JSON"
        tokenize={tokenizeJson}
        pairs
        value={props.value}
        disabled={props.disabled}
        invalid={Boolean(problem())}
        errorLine={problem()?.line}
        onInput={props.onInput}
        class="max-h-[max(20rem,calc(100dvh-24rem))] min-h-80 sm:max-h-[max(20rem,calc(100dvh-20rem))]"
      />
    </div>
  );
}
