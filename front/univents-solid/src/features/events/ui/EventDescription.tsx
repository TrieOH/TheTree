import { Show, createSignal, onSettled } from "solid-js";

export function EventDescription(props: { text: string }) {
  const [expanded, setExpanded] = createSignal(false);
  const [truncated, setTruncated] = createSignal(false);
  let paragraph: HTMLParagraphElement | undefined;
  const measure = () => {
    if (paragraph && !expanded()) {
      setTruncated(paragraph.scrollHeight > paragraph.clientHeight + 1);
    }
  };
  onSettled(() => {
    measure();
    if (!paragraph) return;
    const observer = new ResizeObserver(measure);
    observer.observe(paragraph);
    return () => observer.disconnect();
  });

  return (
    <div class="mt-6 w-full border-l-2 border-primary/50 pl-4 text-left sm:pl-5">
      <p
        ref={(element) => { paragraph = element; }}
        class={`whitespace-pre-line text-sm leading-relaxed text-muted-foreground sm:text-base ${expanded() ? "" : "line-clamp-4 sm:line-clamp-8"}`}
      >
        {props.text}
      </p>
      <Show when={truncated() || expanded()}>
        <button
          type="button"
          aria-expanded={expanded() ? "true" : "false"}
          onClick={() => setExpanded((value) => !value)}
          class="mt-1 inline-flex min-h-11 items-center text-sm font-medium text-primary hover:underline focus-visible:outline-2 focus-visible:outline-primary"
        >
          {expanded() ? "Ver menos" : "Ver mais"}
        </button>
      </Show>
    </div>
  );
}
