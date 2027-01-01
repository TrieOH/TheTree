import { describe, expect, test } from "bun:test";
import { matchingOperations, preview } from "../src/features/home/explorer";
import { operations, routes, webhook } from "../src/features/home/operations";

describe("Busca de operações", () => {
  test("combina método, rota e texto sem acentos", () => {
    expect(matchingOperations("  GET historico  timeline ")).toEqual([
      routes.history,
    ]);
    expect(matchingOperations("POST /refunds")).toEqual([routes.refund]);
  });
  test("aceita busca vazia e trata termos sem resultado", () => {
    expect(matchingOperations(" ")).toEqual(operations);
    expect(matchingOperations("inexistente")).toEqual([]);
  });
});
describe("Terminal", () => {
  test.each(operations)(
    "exibe o exemplo de $title e volta ao comando",
    (op) => {
      const command = preview(op, "command");
      expect(command.next).toBe("response");
      const response = preview(op, command.next);
      expect(response.body).toEqual(op.response);
      expect(response.status).toStartWith(String(op.status));
      if (op === routes.createPix) {
        expect(response.next).toBe("event");
        const event = preview(op, response.next);
        expect(event.body).toEqual(webhook);
        expect(event.next).toBe("command");
      } else expect(response.next).toBe("command");
    },
  );
});
