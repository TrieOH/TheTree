import { createMemo, createSignal, onSettled } from "solid-js";
import { operations, routes, webhook, type Operation } from "./operations";

export type View = "command" | "response" | "event";
const normalize = (value: string) =>
  value
    .normalize("NFD")
    .replace(/\p{Diacritic}/gu, "")
    .toLowerCase();
const catalog = operations.map((operation) => ({
  operation,
  text: normalize(
    [
      operation.title,
      operation.method,
      operation.path,
      operation.description,
    ].join(" "),
  ),
}));

export function matchingOperations(query: string) {
  const words = normalize(query).trim().split(/\s+/);
  return catalog
    .filter((entry) => words.every((word) => entry.text.includes(word)))
    .map((entry) => entry.operation);
}

export function preview(op: Operation, view: View) {
  switch (view) {
    case "command":
      return {
        title: "cURL",
        action: "Ver resposta",
        next: "response",
        status: null,
        body: null,
      } as const;
    case "response": {
      const pix = op === routes.createPix;
      return {
        title: "Exemplo parcial",
        action: pix ? "Ver webhook" : "Ver cURL",
        next: pix ? "event" : "command",
        status: op.status === 201 ? "201 Created" : "200 OK",
        body: op.response,
      } as const;
    }
    case "event":
      return {
        title: "Evento de exemplo",
        action: "Ver cURL",
        next: "command",
        status: webhook.event_type,
        body: webhook,
      } as const;
  }
}

export function createExplorer() {
  const [query, setQuery] = createSignal("", { name: "operationQuery" });
  const [selection, setSelection] = createSignal<Operation | null>(null, {
    name: "selection",
  });
  const [view, setView] = createSignal<View>("command", {
    name: "terminalView",
  });
  const results = createMemo(() => matchingOperations(query()), {
    name: "matches",
  });
  const current = createMemo<Operation | undefined>(
    () => selection() ?? results()[0],
    { name: "operation" },
  );
  let output: HTMLElement;
  let list: HTMLElement;

  function select(operation: Operation | null) {
    setSelection(operation);
    setView("command");
  }
  function filter(text: string) {
    setQuery(text);
    select(null);
    list.scrollTop = 0;
  }
  function focusOutput() {
    output.scrollIntoView({ block: "center" });
    output.focus({ preventScroll: true });
  }
  function open(op: Operation) {
    setQuery("");
    select(op);
    onSettled(() => {
      list
        .querySelector('[aria-pressed="true"]')
        ?.scrollIntoView({ block: "nearest" });
      focusOutput();
    });
  }
  return {
    query,
    results,
    current,
    view,
    setView,
    select,
    filter,
    open,
    focusOutput,
    listRef: (el: HTMLElement) => {
      list = el;
    },
    outputRef: (el: HTMLElement) => {
      output = el;
    },
  };
}
export type Explorer = ReturnType<typeof createExplorer>;
