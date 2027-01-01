import { expect, test } from "bun:test";
import {
  readBatch,
  readNewest,
} from "../src/features/transactions/model/report-pages";

test("o relatório continua depois de mil pagamentos sem repetir páginas", async () => {
  const payments = Array.from({ length: 1234 }, (_, i) => 1234 - i);
  const offsets: number[] = [];
  async function read(cursor = "0") {
    const start = Number(cursor);
    offsets.push(start);
    return {
      items: payments.slice(start, start + 200),
      next_cursor: start + 200 < payments.length ? String(start + 200) : null,
    };
  }
  const first = await readBatch(read);
  expect(first.cursor).toBe("1000");
  expect(offsets).toHaveLength(5);
  const rest = await readBatch(read, first.cursor);
  expect(rest.cursor).toBeUndefined();
  expect([...first.items, ...rest.items]).toEqual(payments);
  expect(offsets).toEqual([0, 200, 400, 600, 800, 1000, 1200]);
});

test("uma página basta para uma carteira com poucos pagamentos", async () => {
  let calls = 0;
  const batch = await readBatch(async () => ({
    items: [++calls],
    next_cursor: null,
  }));
  expect(batch.items).toEqual([1]);
  expect(batch.cursor).toBeUndefined();
});

test("interrompe a leitura se a API repetir o cursor", async () => {
  await expect(
    readBatch(async () => ({ items: [], next_cursor: "a" })),
  ).rejects.toThrow("Cursor");
});

test("cancelar impede novas consultas", async () => {
  const controller = new AbortController();
  let calls = 0;
  await expect(
    readBatch(
      async () => {
        calls++;
        controller.abort();
        return { items: [1], next_cursor: "a" };
      },
      undefined,
      controller.signal,
    ),
  ).rejects.toThrow();
  expect(calls).toBe(1);
});

test("a auditoria mantém o limite dos eventos mais novos", async () => {
  const result = await readNewest([{}], 3, async (_, cursor) =>
    cursor
      ? { items: [2, 1], next_cursor: null }
      : { items: [4, 3], next_cursor: "a" },
  );
  expect(result).toEqual({ items: [4, 3, 2], complete: false });
});
