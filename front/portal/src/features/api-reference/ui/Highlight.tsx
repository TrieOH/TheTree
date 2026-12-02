import { For } from "solid-js";

/**
 * Text with the filter's matches marked; `params` also picks out
 * `{path_params}` the way paths are shown everywhere.
 */
export function Highlight(props: { text: string; query: string; params?: boolean }) {
  const parts = () => {
    const q = props.query.trim().toLowerCase();
    const out: { text: string; mark: boolean; param: boolean }[] = [];
    const pieces = props.params ? props.text.split(/(\{[^}]+\})/) : [props.text];
    for (const piece of pieces) {
      const param = !!props.params && piece.startsWith("{");
      if (!q) {
        out.push({ text: piece, mark: false, param });
        continue;
      }
      let at = 0;
      const lower = piece.toLowerCase();
      for (let i = lower.indexOf(q); i >= 0; i = lower.indexOf(q, at)) {
        if (i > at) out.push({ text: piece.slice(at, i), mark: false, param });
        out.push({ text: piece.slice(i, i + q.length), mark: true, param });
        at = i + q.length;
      }
      if (at < piece.length) out.push({ text: piece.slice(at), mark: false, param });
    }
    return out;
  };
  return (
    <For each={parts()}>
      {(part) =>
        part.mark ? (
          <mark class={part.param ? "rounded-sm bg-accent/30 text-accent" : "rounded-sm bg-accent/30 text-inherit"}>{part.text}</mark>
        ) : part.param ? (
          <span class="text-accent">{part.text}</span>
        ) : (
          part.text
        )
      }
    </For>
  );
}
