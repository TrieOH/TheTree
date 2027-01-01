export const labels = {
  summary: "Resumo financeiro",
  volume: "Volume aprovado",
  attention: "Precisa de você",
  methods: "Pix e cartão",
  recent: "Transações recentes",
  status: "Pagamentos por status",
  hours: "Horários de pico",
  outcome: "Evolução das aprovações",
  refusals: "Motivos de recusa",
};
export type Block = keyof typeof labels;
export const blocks = Object.keys(labels) as Block[];
export const defaults: Block[] = [
  "summary",
  "volume",
  "attention",
  "methods",
  "recent",
];

export function readLayout(value: string | null) {
  const selected = value
    ?.split(",")
    .filter((id): id is Block => Object.hasOwn(labels, id));
  return selected?.length ? [...new Set(selected)] : defaults;
}

export function move(layout: Block[], id: Block, target: number) {
  if (!layout.includes(id) || target < 0 || target >= layout.length)
    return layout;
  const next = layout.filter((item) => item !== id);
  next.splice(target, 0, id);
  return next;
}

export const presets: Record<string, Block[]> = {
  Padrão: defaults,
  Desempenho: ["summary", "volume", "methods", "status"],
  Análise: ["hours", "outcome", "refusals", "status"],
  Operação: ["attention", "status", "recent"],
};

export function resizable(id: Block) {
  return id !== "summary" && id !== "recent";
}

export function dashboard(value: string | null) {
  const [order, wide] = value?.split(":") ?? [];
  const layout = readLayout(order ?? null);
  return {
    layout,
    wide: wide
      ? layout.filter((id) => resizable(id) && wide.split(",").includes(id))
      : [],
  };
}
export type DashboardLayout = ReturnType<typeof dashboard>;
export function serialize({ layout, wide }: DashboardLayout) {
  return (
    layout.join(",") + ":" + wide.filter((id) => layout.includes(id)).join(",")
  );
}

export function blockWidth(id: Block, wide: Block[]) {
  if (!resizable(id) || wide.includes(id)) return "basis-full";
  return ["volume", "hours", "outcome"].includes(id)
    ? "basis-full lg:basis-[60%]"
    : "basis-full lg:basis-[31%]";
}
