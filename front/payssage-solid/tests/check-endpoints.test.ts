import { expect, test } from "bun:test";
import { checkEndpoints } from "../src/features/webhooks/model/check-endpoints";

test("limita consultas simultâneas e preserva falhas conhecidas quando uma consulta falha", async () => {
  let active = 0,
    peak = 0;
  const endpoints = Array.from({ length: 12 }, (_, index) => index);
  const result = await checkEndpoints(endpoints, async (id) => {
    peak = Math.max(peak, ++active);
    await Promise.resolve();
    active--;
    if (id === 2) throw new Error("offline");
    return id === 1 || id === 11;
  });
  expect(peak).toBe(4);
  expect(result).toEqual({ failing: [1, 11], incomplete: true });
});

test("sem endpoints ativos a verificação termina sem consultas", async () => {
  expect(await checkEndpoints([], async () => true)).toEqual({
    failing: [],
    incomplete: false,
  });
});
