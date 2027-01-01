import { expect, test, spyOn } from "bun:test";
import server from "../src/server";
import { BFF_PATH } from "@trieoh/front-core/auth/bff/constants";
import { IMAGE_PREPROCESS_PATH } from "@trieoh/front-core/storage/routes";

const env = {
  ASSETS: { fetch: async () => new Response("app") },
  VITE_AUTH_API_URL: "https://identityx.test",
  VITE_API_URL: "https://api.test",
  VITE_TRIEOH_AUTH_PROJECT_ID: "payssage-test",
  AUTH_SESSION_PASSWORD: "x".repeat(40),
};

function call(op: string, cookie = "", input?: unknown) {
  return server.fetch(
    new Request("https://app.test" + BFF_PATH, {
      method: "POST",
      headers: { "Content-Type": "application/json", Cookie: cookie },
      body: JSON.stringify({ op, input }),
    }),
    env,
  );
}

test("uma visita sem cookie não restaura sessão", async () => {
  expect(await (await call("restore")).json()).toMatchObject({
    isAuthenticated: false,
  });
});

function makeTokens() {
  const encode = (data: unknown) =>
    Buffer.from(JSON.stringify(data)).toString("base64url");
  const claims = {
    subject: { id: "actor-1", project_id: env.VITE_TRIEOH_AUTH_PROJECT_ID },
    exp: Math.floor(Date.now() / 1000) + 3600,
  };
  return {
    access_token: [encode({ alg: "HS256" }), encode(claims), "signature"].join(
      ".",
    ),
    refresh_token: "example.refresh.token",
    access_expires_at: new Date(Date.now() + 3600000).toISOString(),
    refresh_expires_at: new Date(Date.now() + 86400000).toISOString(),
  };
}

test("o Worker mantém a sessão do Payssage e remove o cookie ao sair", async () => {
  const tokens = makeTokens();
  const upstream = spyOn(globalThis, "fetch").mockImplementation(
    async (input) => {
      const url = new URL(input instanceof Request ? input.url : String(input));
      expect(url.origin).toBe(env.VITE_AUTH_API_URL);
      if (url.pathname === "/auth/login") return Response.json(tokens);
      if (url.pathname === "/auth/introspect")
        return Response.json({ cred: { type: "token" } });
      return new Response(null, { status: 204 });
    },
  );
  try {
    const login = await call("login", "", {
      email: "test@example.test",
      password: "example",
    });
    const header = login.headers.get("Set-Cookie") ?? "";
    expect(header).toContain("payssage-solid-auth=");
    expect(header).toContain("HttpOnly");
    expect(header).toContain("Secure");
    expect(await login.text()).not.toContain(tokens.access_token);
    const cookie = header.split(";")[0];
    expect(await (await call("restore", cookie)).json()).toMatchObject({
      isAuthenticated: true,
      profile: { id: "actor-1" },
    });
    expect((await call("logout", cookie)).headers.get("Set-Cookie")).toContain(
      "Max-Age=0",
    );
  } finally {
    upstream.mockRestore();
  }
});

test("o Worker entrega um CSV como texto e um erro como problema", async () => {
  const csv = "id,amount_cents\n1,1500\n";
  const upstream = spyOn(globalThis, "fetch").mockImplementation(
    async (input) => {
      const url = new URL(input instanceof Request ? input.url : String(input));
      if (url.pathname === "/auth/login") return Response.json(makeTokens());
      if (url.pathname === "/auth/introspect")
        return Response.json({ cred: { type: "token" } });
      if (url.pathname === "/export.csv")
        return new Response(csv, {
          headers: { "Content-Type": "text/csv; charset=utf-8" },
        });
      return Response.json(
        { type: "https://api.test/problems/forbidden" },
        { status: 403 },
      );
    },
  );
  try {
    const login = await call("login", "", {
      email: "test@example.test",
      password: "example",
    });
    const cookie = (login.headers.get("Set-Cookie") ?? "").split(";")[0];
    const get = async (path: string) =>
      (await call("request", cookie, { path, method: "GET" })).json();
    expect(await get("/export.csv")).toMatchObject({
      success: true,
      code: 200,
      data: csv,
    });
    expect(await get("/other.csv")).toMatchObject({
      success: false,
      code: 403,
      error_id: "forbidden",
    });
  } finally {
    upstream.mockRestore();
  }
});

test("o endpoint de sessão só aceita POST JSON da própria origem no navegador", async () => {
  const request = (method: string, origin: string, type: string) =>
    server.fetch(
      new Request("https://app.test" + BFF_PATH, {
        method,
        headers: { Origin: origin, "Content-Type": type },
      }),
      env,
    );
  expect(
    (await request("GET", "https://app.test", "application/json")).status,
  ).toBe(405);
  expect(
    (await request("POST", "https://other.test", "application/json")).status,
  ).toBe(403);
  expect((await request("POST", "https://app.test", "text/plain")).status).toBe(
    415,
  );
});

test("em produção, o Worker chama as APIs pela ligação privada e informa o IP", async () => {
  const calls: string[] = [];
  const api = (name: string, answer: (path: string) => unknown) => ({
    fetch: async (url: string, init: RequestInit) => {
      const { pathname } = new URL(url);
      const ip = new Headers(init.headers).get("X-Client-IP");
      calls.push(`${name} ${pathname} ${ip}`);
      return Response.json(answer(pathname));
    },
  });
  const bound = {
    ...env,
    IDENTITYX_API: api("identityx", (path) =>
      path === "/auth/login" ? makeTokens() : { cred: { type: "token" } },
    ),
    PAYSSAGE_API: api("payssage", () => ({ items: [] })),
  };
  const send = (op: string, input: unknown, cookie = "") =>
    server.fetch(
      new Request("https://app.test" + BFF_PATH, {
        method: "POST",
        headers: {
          "Content-Type": "application/json",
          "CF-Connecting-IP": "203.0.113.7",
          Cookie: cookie,
        },
        body: JSON.stringify({ op, input }),
      }),
      bound,
    );
  const network = spyOn(globalThis, "fetch");
  try {
    const login = await send("login", {
      email: "test@example.test",
      password: "example",
    });
    const cookie = (login.headers.get("Set-Cookie") ?? "").split(";")[0];
    const wallets = await send(
      "request",
      { path: "/wallets", method: "GET" },
      cookie,
    );
    expect(await wallets.json()).toMatchObject({ success: true });
    expect(calls).toContain("identityx /auth/login 203.0.113.7");
    expect(calls).toContain("payssage /wallets 203.0.113.7");
    expect(network).not.toHaveBeenCalled();
  } finally {
    network.mockRestore();
  }
});

test("sem o armazenamento configurado, o envio de foto responde 503", async () => {
  const send = (origin?: string) =>
    server.fetch(
      new Request("https://app.test" + IMAGE_PREPROCESS_PATH, {
        method: "POST",
        headers: origin ? { Origin: origin } : {},
      }),
      env,
    );
  expect((await send("https://app.test")).status).toBe(503);
  expect((await send()).status).toBe(403);
});

test("com o armazenamento configurado, só quem entrou envia foto", async () => {
  const answer = await server.fetch(
    new Request("https://app.test" + IMAGE_PREPROCESS_PATH, {
      method: "POST",
      headers: { Origin: "https://app.test" },
    }),
    {
      ...env,
      S3_ENDPOINT: "https://s3.test",
      S3_BUCKET: "payssage",
      S3_ACCESS_KEY_ID: "test",
      S3_SECRET_ACCESS_KEY: "test",
    },
  );
  expect(answer.status).toBe(401);
});
