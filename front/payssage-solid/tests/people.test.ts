import { afterEach, beforeEach, expect, spyOn, test } from "bun:test";
import { BFF_PATH } from "@trieoh/front-core/auth/bff/constants";
import {
  PEOPLE_PATH,
  peopleOf,
  personName,
} from "../src/features/organizations/model/people";
import server from "../src/server";

const env = {
  ASSETS: { fetch: async () => new Response("app") },
  VITE_AUTH_API_URL: "https://identityx.test",
  VITE_API_URL: "https://api.test",
  VITE_TRIEOH_AUTH_PROJECT_ID: "project",
  AUTH_SESSION_PASSWORD: "x".repeat(40),
  IDENTITYX_ACCESS_API_KEY: "service-key",
};
type Env = Parameters<typeof server.fetch>[1];
const org = "01a0026c-f093-7f7d-b751-000000000001";

const encode = (data: unknown) =>
  Buffer.from(JSON.stringify(data)).toString("base64url");
const later = new Date(Date.now() + 3_600_000);
const tokens = {
  access_token: [
    encode({ alg: "HS256" }),
    encode({
      subject: { id: "ana", project_id: "project" },
      exp: later.getTime() / 1000,
    }),
    "signature",
  ].join("."),
  refresh_token: "refresh",
  access_expires_at: later.toISOString(),
  refresh_expires_at: later.toISOString(),
};

/** What reached IdentityX's people, by whom and asking for which IDs. */
let asked: { path: string; key: string | null; ids: string[] }[] = [];
let team: () => Response;
let identity: (path: string) => Response | undefined;
let upstream: ReturnType<typeof spyOn>;
let log: ReturnType<typeof spyOn>;

beforeEach(() => {
  asked = [];
  team = () =>
    Response.json({ items: [{ member_id: "ana" }, { member_id: "bia" }] });
  identity = () => undefined;
  log = spyOn(console, "error").mockImplementation(() => undefined);
  upstream = spyOn(globalThis, "fetch").mockImplementation((async (
    input: RequestInfo | URL,
    init?: RequestInit,
  ) => {
    const { pathname, origin } = new URL(String(input));
    const headers = new Headers(init?.headers);
    if (pathname === "/auth/login") return Response.json(tokens);
    if (pathname === "/auth/introspect")
      return Response.json({ cred: { type: "token" } });
    if (origin === env.VITE_API_URL) {
      expect(pathname).toBe(`/organizations/${org}/members`);
      expect(headers.has("X-API-Key")).toBe(false);
      // The API only answers who is signed in.
      return headers.get("Authorization") === `Bearer ${tokens.access_token}`
        ? team()
        : new Response(null, { status: 401 });
    }
    const { actor_ids: ids } = JSON.parse(String(init?.body));
    asked.push({ path: pathname, key: headers.get("X-API-Key"), ids });
    return (
      identity(pathname) ??
      Response.json({
        items: pathname.endsWith("actors:batch")
          ? ids.map((id: string) => ({ id, email: `${id}@x.test` }))
          : [
              {
                actor_id: "bia",
                handle: "bia",
                pfp_url: "bia.png",
                profile: { display_name: " Bia Lima " },
              },
            ],
      })
    );
  }) as typeof fetch);
});
afterEach(() => {
  upstream.mockRestore();
  log.mockRestore();
});

async function signIn() {
  const answer = await server.fetch(
    new Request("https://app.test" + BFF_PATH, {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({
        op: "login",
        input: { email: "ana@x.test", password: "example" },
      }),
    }),
    env as unknown as Env,
  );
  return (answer.headers.get("Set-Cookie") ?? "").split(";")[0]!;
}
const people = (
  cookie: string,
  {
    body = { organization_id: org } as unknown,
    origin = "https://app.test" as string | undefined,
    settings = env as object,
  } = {},
) =>
  server.fetch(
    new Request("https://app.test" + PEOPLE_PATH, {
      method: "POST",
      headers: {
        "Content-Type": "application/json",
        Cookie: cookie,
        ...(origin && { Origin: origin }),
      },
      body: JSON.stringify(body),
    }),
    settings as Env,
  );

test("quem é da equipe vê nome, e-mail e foto dos colegas", async () => {
  const answer = await people(await signIn());
  expect(answer.status).toBe(200);
  expect(answer.headers.get("Cache-Control")).toBe("no-store");
  expect(await answer.json()).toEqual({
    items: [
      { id: "ana", email: "ana@x.test" },
      { id: "bia", name: "Bia Lima", email: "bia@x.test", photo: "bia.png" },
    ],
  });
  expect(asked.map(({ path }) => path).toSorted()).toEqual([
    "/projects/project/actors:batch",
    "/projects/project/profiles:batch",
  ]);
  expect(asked.every(({ key }) => key === "service-key")).toBe(true);
});
test("quem não entrou, ou não é da equipe, não chega ao IdentityX", async () => {
  expect((await people("")).status).toBe(401);
  team = () =>
    Response.json(
      { type: "https://api.test/problems/not-org-member" },
      { status: 403 },
    );
  expect((await people(await signIn())).status).toBe(403);
  expect(asked).toEqual([]);
});
test("IDs mandados pelo navegador são ignorados", async () => {
  await people(await signIn(), {
    body: { organization_id: org, actor_ids: ["outra"], ids: ["outra"] },
  });
  expect(asked.length).toBe(2);
  for (const { ids } of asked) expect(ids).toEqual(["ana", "bia"]);
});
test("recusa outra origem, organização inválida e falta de chave", async () => {
  const cookie = await signIn();
  const other = await people(cookie, { origin: "https://other.test" });
  expect(other.status).toBe(403);
  expect((await people(cookie, { origin: "" })).status).toBe(403);
  for (const id of ["../wallets", 1, undefined])
    expect(
      (await people(cookie, { body: { organization_id: id } })).status,
    ).toBe(400);
  const settings = { ...env, IDENTITYX_ACCESS_API_KEY: "" };
  expect((await people(cookie, { settings })).status).toBe(503);
  expect(asked).toEqual([]);
});
test("se o IdentityX falha, responde 502 sem dizer o motivo", async () => {
  identity = () => Response.json({ detail: "secret" }, { status: 500 });
  const answer = await people(await signIn());
  expect(answer.status).toBe(502);
  expect(await answer.text()).toBe("{}");
});
test("uma equipe grande é pedida em partes", async () => {
  const items = Array.from({ length: 450 }, (_, i) => ({
    member_id: `m${i}`,
  }));
  team = () => Response.json({ items });
  const answer = await people(await signIn());
  const { items: found } = (await answer.json()) as { items: unknown[] };
  expect(found.length).toBe(450);
  expect(Math.max(...asked.map(({ ids }) => ids.length))).toBe(200);
});
test("sem o nome mostra o e-mail, e sem nada o ID", () => {
  const id = "01a0026c-f093-7f7d-b751-a54a7d9b42d0";
  expect(personName({ id, name: "Ana", email: "a@x" })).toBe("Ana");
  expect(personName({ id, email: "a@x" })).toBe("a@x");
  expect(personName({ id })).toBe("01a0026c…42d0");
  const member = {
    organization_id: org,
    member_id: id,
    role: "admin",
    joined_at: "",
  } as const;
  expect(peopleOf([member])).toEqual([{ id, role: "admin" }]);
  expect(peopleOf([member], [{ id, name: "Ana" }, { id: "x" }])).toEqual([
    { id, name: "Ana", role: "admin" },
  ]);
});
