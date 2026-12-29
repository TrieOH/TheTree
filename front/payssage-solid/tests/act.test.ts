import { beforeEach, expect, mock, test } from "bun:test";
import { Effect } from "effect";

const said: string[] = [];
void mock.module("@trieoh/ui-solid", () => ({
  toast: {
    success: (text: string) => said.push(`ok: ${text}`),
    error: (text: string) => said.push(`erro: ${text}`),
  },
}));
const { act, ask, Problem } = await import("../src/shared/lib/act");

const refused = (error_id: string) => () =>
  Promise.reject({ envelope: { code: 409, error_id } });
beforeEach(() => {
  said.length = 0;
});

test("o que dá certo é avisado e segue com a resposta", async () => {
  const after = mock();
  await act(
    ask(() => Promise.resolve(7), "Falhou."),
    { done: "Salvo.", after },
  );
  expect(said).toEqual(["ok: Salvo."]);
  expect(after).toHaveBeenCalledWith(7);
});
test("o que falha usa o texto do problema da API, ou o geral", async () => {
  const names = { "name-taken": "Esse nome já existe." };
  const after = mock();
  await act(ask(refused("name-taken"), "Falhou.", names), { after });
  await act(ask(refused("other"), "Falhou.", names), { after });
  expect(said).toEqual(["erro: Esse nome já existe.", "erro: Falhou."]);
  expect(after).not.toHaveBeenCalled();
});
test("um formulário mostra o problema nele, sabendo a causa", async () => {
  const onProblem = mock();
  await act(ask(refused("name-taken"), "Falhou."), { onProblem });
  expect(said).toEqual([]);
  expect(onProblem).toHaveBeenCalledWith("Falhou.", {
    envelope: { code: 409, error_id: "name-taken" },
  });
});
test("em passos seguidos, o primeiro que falha para os outros", async () => {
  const second = mock(() => Promise.resolve());
  await act(
    Effect.gen(function* () {
      const found = yield* ask(() => Promise.resolve([]), "Não buscou.");
      if (!found.length) yield* new Problem({ text: "Ninguém encontrado." });
      yield* ask(second, "Não enviou.");
    }),
    { done: "Enviado." },
  );
  expect(said).toEqual(["erro: Ninguém encontrado."]);
  expect(second).not.toHaveBeenCalled();
});
