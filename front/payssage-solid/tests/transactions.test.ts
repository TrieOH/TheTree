import { expect, test } from "bun:test";
import type { ListWalletIntentsParams } from "@trieoh/payssage-api/schemas";
import { problemText, httpStatus } from "../src/shared/lib/api-response";
import {
  readPeriod,
  periodBefore,
  periodText,
  writePeriod,
} from "../src/features/transactions/model/period";
import {
  chosenItems,
  itemsLeft,
  refundable,
} from "../src/features/transactions/model/refund";
import {
  byMoment,
  byRefusal,
  currenciesIn,
  measure,
  overTime,
  unitFor,
} from "../src/features/transactions/model/report";
import {
  matchPayments,
  readScope,
  transactionSearch,
} from "../src/features/transactions/model/search";
import {
  dateFilters,
  readMoney,
} from "../src/features/transactions/model/transactions";
import { transactionKeys } from "../src/shared/lib/query-keys";

const payment = {
  currency: "BRL",
  status: "succeeded",
  status_detail: null,
  method: "pix",
  amount_cents: 12500,
  refunded_cents: 0,
  fee_cents: 500,
  fee_received_cents: null,
  fee_refunded_cents: 0,
  created_at: new Date(2026, 11, 28, 9).toISOString(),
} as const;
const now = new Date(2026, 11, 28, 15);

test("o volume inclui o pagamento original sem duplicar devoluções parciais ou integrais", () => {
  const totals = measure([
    { ...payment, refunded_cents: 300 },
    { ...payment, status: "refunded", refunded_cents: 12500 },
    { ...payment, status: "rejected" },
    { ...payment, status: "cancelled" },
    { ...payment, status: "failed" },
    { ...payment, status: "charged_back" },
  ]);
  expect(totals).toMatchObject({
    count: 6,
    approved: 25000,
    refunded: 12800,
    open: 0,
    ticket: 12500,
  });
  expect(totals.approvalRate).toBeCloseTo(2 / 6);
});
test("pagamentos em aberto ficam fora do volume e da taxa de aprovação", () => {
  expect(
    measure([
      payment,
      { ...payment, status: "in_review" },
      { ...payment, status: "pending" },
      { ...payment, status: "processing" },
    ]),
  ).toMatchObject({ approved: 12500, open: 37500, closed: 1, approvalRate: 1 });
  expect(measure([])).toMatchObject({ ticket: 0, approvalRate: 0 });
});
test("a taxa usa o que o provedor informou e desconta o que voltou", () => {
  expect(
    measure([
      payment,
      { ...payment, fee_received_cents: 480, fee_refunded_cents: 80 },
    ]).fee,
  ).toBe(900);
});
test("a moeda mais usada vem primeiro", () => {
  expect(
    currenciesIn([{ ...payment, currency: "USD" }, payment, payment]),
  ).toEqual(["BRL", "USD"]);
  expect(currenciesIn([])).toEqual([]);
});
test("o gráfico mostra também os dias sem pagamento", () => {
  const from = new Date(2026, 11, 26);
  const days = overTime([payment], from, now);
  expect(days.map((day) => day.start.getDate())).toEqual([26, 27, 28]);
  expect(days.map((day) => day.approved)).toEqual([0, 0, 12500]);
});
test("períodos longos viram semanas, de segunda a domingo, e depois meses", () => {
  expect(unitFor(new Date(2026, 10, 29), now)).toBe("day");
  expect(unitFor(new Date(2026, 8, 30), now)).toBe("week");
  expect(unitFor(new Date(2025, 0, 1), now)).toBe("month");
  const weeks = overTime([payment], new Date(2026, 8, 30), now);
  expect(weeks[0].start).toEqual(new Date(2026, 8, 28));
  expect(weeks.at(-1)).toMatchObject({
    start: new Date(2026, 11, 28),
    approved: 12500,
  });
});
test("as recusas sem motivo contam como outro motivo", () => {
  expect(
    byRefusal([
      { ...payment, status: "rejected", status_detail: "expired_card" },
      { ...payment, status: "rejected" },
      { ...payment, status: "failed" },
      { ...payment, status_detail: "high_risk" },
    ]),
  ).toEqual([
    { reason: "other", count: 2 },
    { reason: "expired_card", count: 1 },
  ]);
});
test("o mapa de horários começa na segunda, em blocos de duas horas", () => {
  const sunday = new Date(2026, 11, 27, 23, 59).toISOString();
  const week = byMoment([payment, { ...payment, created_at: sunday }]);
  expect(week[0][4]).toBe(1);
  expect(week[6][11]).toBe(1);
  expect(week.flat().reduce((sum, count) => sum + count, 0)).toBe(2);
});

test("sem período na URL valem os últimos 30 dias, com hoje", () => {
  expect(readPeriod({}, now)).toEqual({
    key: "30d",
    from: new Date(2026, 10, 29),
    to: new Date(2026, 11, 28),
  });
  expect(
    readPeriod(transactionSearch.parse({ period: "banana" }), now).key,
  ).toBe("30d");
  expect(readPeriod({ period: "custom", from: "2026-02-31" }, now).key).toBe(
    "30d",
  );
  expect(readPeriod({ period: "all" }, now)).toMatchObject({
    from: null,
    to: null,
  });
});
test("um período escolhido vai para a URL e volta igual", () => {
  const range = { from: new Date(2026, 9, 3), to: new Date(2026, 9, 9) };
  const search = writePeriod(range);
  expect(search).toEqual({
    period: "custom",
    from: "2026-10-03",
    to: "2026-10-09",
  });
  expect(readPeriod(search, now)).toEqual({ key: "custom", ...range });
  expect(
    readPeriod({ period: "custom", from: "2026-10-09", to: "2026-10-03" }, now),
  ).toEqual({ key: "custom", ...range });
});
test("a comparação usa o mesmo número de dias, logo antes", () => {
  expect(periodBefore(readPeriod({ period: "7d" }, now))).toEqual({
    from: new Date(2026, 11, 15),
    to: new Date(2026, 11, 21),
  });
  expect(periodBefore({ from: null, to: null })).toEqual({
    from: null,
    to: null,
  });
});
test("a URL só vira filtro quando o valor existe na API", () => {
  const good = readScope({ method: "pix", status: "succeeded" }, now);
  expect(good.params.method).toBe("pix");
  expect(good.status).toBe("succeeded");
  const bad = readScope(
    transactionSearch.parse({ method: "boleto", status: "x", seller: "" }),
    now,
  );
  expect(bad.params.method).toBeUndefined();
  expect(bad.params.seller_id).toBeUndefined();
  expect(bad.status).toBeUndefined();
  expect(bad.reportParams.since).toBe(new Date(2026, 9, 30).toISOString());
});

test("o valor digitado vira centavos", () => {
  for (const [text, cents] of [
    ["12", 1200],
    ["12,5", 1250],
    ["1.234,56", 123456],
    ["1234.50", 123450],
    ["1.234", 123400],
    ["R$ 0,99", 99],
    [",5", 50],
    ["", undefined],
    ["abc", undefined],
  ] as const)
    expect(readMoney(text)).toBe(cents);
});
test("só um pagamento aprovado tem o que devolver", () => {
  expect(refundable({ ...payment, refunded_cents: 500 })).toBe(12000);
  expect(refundable({ ...payment, status: "pending" })).toBe(0);
  expect(refundable({ ...payment, status: "charged_back" })).toBe(0);
});
test("a devolução por itens não passa do que sobrou", () => {
  const items = itemsLeft([
    {
      id: "a",
      name: "Ingresso",
      quantity: 3,
      unit_price_cents: 5000,
      refunded_quantity: 1,
    },
    {
      id: "b",
      name: "Copo",
      quantity: 1,
      unit_price_cents: 900,
      refunded_quantity: 1,
    },
  ]);
  expect(items.map(({ id, left }) => ({ id, left }))).toEqual([
    { id: "a", left: 2 },
  ]);
  expect(chosenItems({ a: 9, b: 1 }, items)).toEqual({
    chosen: [{ item_id: "a", quantity: 2 }],
    cents: 10000,
  });
  expect(chosenItems({}, items)).toEqual({ chosen: [], cents: 0 });
});
test("o erro da API vira o texto do problema, da permissão ou o geral", () => {
  const error = (code: number, error_id?: string) => ({
    envelope: { code, error_id },
  });
  const texts = { "refund-too-much": "Passou do valor." };
  expect(problemText(error(409, "refund-too-much"), "Falhou.", texts)).toBe(
    "Passou do valor.",
  );
  expect(problemText(error(403), "Falhou.", texts)).toContain("permissão");
  expect(problemText(error(500), "Falhou.", texts)).toBe("Falhou.");
  expect(problemText(undefined, "Falhou.")).toBe("Falhou.");
  expect(httpStatus({ status: 404 })).toBe(404);
});
test("o filtro inclui o último dia e termina à meia-noite local seguinte", () => {
  const from = new Date(2026, 11, 30, 15);
  expect(dateFilters({ from, to: new Date(2026, 11, 31) })).toEqual({
    since: new Date(2026, 11, 30).toISOString(),
    until: new Date(2027, 0, 1).toISOString(),
  });
  expect(dateFilters({ from, to: null }).until).toBe(
    new Date(2026, 11, 31).toISOString(),
  );
  expect(dateFilters({ from: null, to: null })).toEqual({});
});
test("o cache separa carteira, ambiente, filtros e cursor", () => {
  const keyOf = (id: string, params: ListWalletIntentsParams) =>
    transactionKeys.list("actor", { id, sandbox: true }, params);
  const key = keyOf("one", { sandbox: true });
  expect(key).not.toEqual(keyOf("two", { sandbox: true }));
  for (const params of [
    { sandbox: false },
    { sandbox: true, cursor: "next" },
    { sandbox: true, method: "pix" },
  ] as const)
    expect(key).not.toEqual(keyOf("one", params));
});
test("a busca olha o que a linha mostra, e o ID só desde o começo", () => {
  const payments = [
    { id: "01a17-10480", external_id: "PED-7", status: "succeeded" },
    { id: "01b22-00001", external_id: "PED-10480", status: "failed" },
    { id: "01c33-10480", status: "succeeded" },
  ] as Parameters<typeof matchPayments>[0];
  const found = (text: string, status?: "failed") =>
    matchPayments(payments, text, status).map((item) => item.id);
  expect(found(" ped-1048 ")).toEqual(["01b22-00001"]);
  expect(found("10480")).toEqual(["01b22-00001", "01c33-10480"]);
  expect(found("01A17")).toEqual(["01a17-10480"]);
  expect(found("10480", "failed")).toEqual(["01b22-00001"]);
  expect(found("nada")).toEqual([]);
  expect(transactionSearch.parse({ q: 104 }).q).toBe(104);
});
test("as datas escolhidas só mostram o ano quando ele é outro", () => {
  const text = (from: string, to?: string) =>
    periodText(readPeriod({ period: "custom", from, to }, now), now);
  const year = now.getFullYear();
  expect(text(`${year}-10-03`, `${year}-10-09`)).toBe("03/10 a 09/10");
  expect(text(`${year}-10-03`)).toBe("03/10");
  expect(text("2024-12-20", "2025-01-05")).toBe("20/12/24 a 05/01/25");
});
