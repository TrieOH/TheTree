import { createMemo } from "solid-js";
import { Accordion, Button, CodeBlock } from "@trieoh/ui-solid";
import Play from "~icons/lucide/play";
import { preview, type View } from "./explorer";
import { curlFor, variablesFor, type Operation } from "./operations";

export function CommandPanel(props: {
  operation: Operation;
  view: View;
  onView: (view: View) => void;
}) {
  const panel = createMemo(() => preview(props.operation, props.view), {
    name: "terminalPanel",
  });

  return (
    <>
      <Accordion
        class="border-b border-border px-4"
        items={[
          {
            value: "variables",
            title: props.operation.title + " · Variáveis do cURL",
            content: (
              <>
                <p>{props.operation.description}</p>
                <pre class="mt-3 font-mono text-xs leading-6 whitespace-pre-wrap wrap-anywhere">
                  {variablesFor(props.operation)}
                </pre>
              </>
            ),
          },
        ]}
      />
      <div class="flex-1" aria-live="polite">
        <CodeBlock
          filename={[panel().title, panel().status].filter(Boolean).join(" · ")}
          code={
            props.view === "command"
              ? curlFor(props.operation)
              : JSON.stringify(panel().body, null, 2)
          }
          format={false}
          showLineNumbers={false}
          class="rounded-none border-0 bg-transparent [&_code]:w-full [&_[data-code-line]>span]:whitespace-pre-wrap [&_[data-code-line]>span]:wrap-anywhere"
        />
      </div>
      <div class="flex justify-end border-t border-border bg-card px-3 py-2">
        <Button onClick={() => props.onView(panel().next)}>
          <Play />
          {panel().action}
        </Button>
      </div>
    </>
  );
}
