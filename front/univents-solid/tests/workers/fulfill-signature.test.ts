import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { FULFILL_SIGNATURE_PATH } from "@/features/signatures/model/token";
import worker from "../../src/server";

const APP = "https://app.test";
const REQUEST = "10000000-0000-4000-8000-000000000001";
const EDITION = "20000000-0000-4000-8000-000000000002";
const OTHER_EDITION = "30000000-0000-4000-8000-000000000003";

type Fetch = (url: string, init: RequestInit) => Promise<Response>;
const readRequest = vi.fn<Fetch>();
const sign = vi.fn<Fetch>();
/** What the storage holds, by URL path. */
const stored = new Set<string>();
const storage = vi.fn(async (method: string, path: string) => {
  if (method === "PUT") stored.add(path);
  if (method === "DELETE") stored.delete(path);
  return new Response(null, { status: method === "DELETE" ? 204 : 200 });
});

const env = {
  VITE_AUTH_API_URL: "https://identityx.test",
  VITE_API_URL: "https://api.test/",
  UNIVENTS_API: {
    fetch: (url: string, init: RequestInit) =>
      init.method === "POST" ? sign(url, init) : readRequest(url, init),
  },
  S3_ENDPOINT: "https://s3.test",
  S3_BUCKET: "bucket",
  S3_ACCESS_KEY_ID: "test",
  S3_SECRET_ACCESS_KEY: "test",
  STORAGE_IMAGE_MAX_SIZE_BYTES: "1000",
} as unknown as Env;

const linkToken = (claims: object = { request_id: REQUEST, edition_id: EDITION }) =>
  `header.${btoa(JSON.stringify(claims))}.signature`;
const image = (size = 10, type = "image/webp") =>
  new File([new Uint8Array(size)], "ada.webp", { type });

function post(
  { token = linkToken(), file = image(), origin = APP }:
  { token?: string; file?: File | string; origin?: string | null } = {},
) {
  const body = new FormData();
  body.set("token", token);
  body.set("file", file);
  const headers = new Headers({ "CF-Connecting-IP": "203.0.113.7" });
  if (origin) headers.set("Origin", origin);
  return worker.fetch(new Request(APP + FULFILL_SIGNATURE_PATH, { method: "POST", headers, body }), env);
}

beforeEach(() => {
  vi.clearAllMocks();
  stored.clear();
  readRequest.mockImplementation(async () =>
    Response.json({ id: REQUEST, edition_id: EDITION, status: "pending" }));
  sign.mockImplementation(async () =>
    Response.json({ id: "signature-1", edition_id: EDITION }, { status: 201 }));
  vi.stubGlobal("fetch", (input: RequestInfo | URL, init?: RequestInit) => {
    const request = new Request(input, init);
    return storage(request.method, new URL(request.url).pathname);
  });
});
afterEach(() => {
  vi.unstubAllGlobals();
});

describe("a guest signing from the emailed link", () => {
  it("signs without a session, with the image where the server chose", async () => {
    const response = await post();
    expect(response.status).toBe(201);
    expect(await response.json()).toMatchObject({ id: "signature-1" });

    expect(readRequest.mock.calls[0][0]).toBe(`https://api.test/signature-requests/${REQUEST}`);
    const [url, init] = sign.mock.calls[0];
    expect(url).toBe(
      `https://api.test/signature-requests/fulfill?token=${encodeURIComponent(linkToken())}`,
    );
    expect(new Headers(init.headers).get("X-Client-IP")).toBe("203.0.113.7");
    const { image_url } = JSON.parse(String(init.body)) as { image_url: string };
    expect(image_url).toMatch(new RegExp(`^editions/${EDITION}/signatures/[a-f0-9-]{36}$`));
    expect([...stored]).toEqual([`/bucket/${image_url}`]);
  });

  it("takes the edition from the API, not from the link", async () => {
    await post({ token: linkToken({ request_id: REQUEST, edition_id: OTHER_EDITION }) });
    expect([...stored][0]).toContain(`/editions/${EDITION}/`);
  });

  it.each([403, 404, 409])("removes the image when the API refuses the link with %i", async (status) => {
    sign.mockImplementation(async () => Response.json({}, { status }));
    const response = await post();
    expect(response.status).toBe(status);
    expect(await response.text()).not.toContain("editions/");
    expect(storage).toHaveBeenCalledTimes(2);
    expect(stored.size).toBe(0);
  });

  it.each([
    ["answers 500", async () => Response.json({}, { status: 500 })],
    ["never answers", async () => { throw new Error("offline"); }],
  ])("keeps the image when the API %s, since it may have signed", async (_why, answer) => {
    sign.mockImplementation(answer);
    expect((await post()).status).toBe(502);
    expect(stored.size).toBe(1);
  });

  it.each(["completed", "cancelled", "expired"])("stores nothing for a %s request", async (status) => {
    readRequest.mockImplementation(async () => Response.json({ edition_id: EDITION, status }));
    expect((await post()).status).toBe(409);
    expect(storage).not.toHaveBeenCalled();
    expect(sign).not.toHaveBeenCalled();
  });

  it("stores nothing for a request that doesn't exist", async () => {
    readRequest.mockImplementation(async () => Response.json({}, { status: 404 }));
    expect((await post()).status).toBe(404);
    expect(storage).not.toHaveBeenCalled();
  });

  it.each([
    ["another site", { origin: "https://evil.test" }, 403],
    ["no origin", { origin: null }, 403],
    ["a made-up token", { token: "nonsense" }, 403],
    ["a token naming a path", { token: linkToken({ request_id: "../me", edition_id: EDITION }) }, 403],
    ["no image", { file: "text" }, 400],
    ["a file that isn't an image", { file: image(10, "text/html") }, 400],
    ["an image over the limit", { file: image(1001) }, 400],
  ])("refuses %s before calling anyone", async (_what, input, status) => {
    const response = await post(input);
    expect(response.status).toBe(status);
    expect(await response.json()).toEqual({ error: expect.any(String) });
    expect(readRequest).not.toHaveBeenCalled();
    expect(storage).not.toHaveBeenCalled();
  });
});
