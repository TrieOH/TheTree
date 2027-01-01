/** Enough of an ID to tell it apart. The whole one goes in the title. */
export const shortId = (id: string) => `${id.slice(0, 8)}…${id.slice(-4)}`;

/** "1 carteira", "1.200 pagamentos". */
export const countText = (n: number, one: string, many: string) =>
  `${n.toLocaleString("pt-BR")} ${n === 1 ? one : many}`;
