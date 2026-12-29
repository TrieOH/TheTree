import { expect, mock, test } from "bun:test";

mock.module("cloudflare:workers", () => ({ WorkerEntrypoint: class {} }));
const { forAnySite, preflight } = await import("./edge");

const open = { paths: /^\/forms\/[^/]+\/responses$/, headers: ["Content-Type", "X-Form-Session"] };
const env = { CORS_ALLOWED_ORIGINS: "https://ours.test", CORS_ALLOWED_HEADERS: "Content-Type,Authorization" };

async function call(path: string, origin: string, ask?: string) {
	const headers: Record<string, string> = { Origin: origin };
	if (ask !== undefined) Object.assign(headers, { "Access-Control-Request-Method": "POST", "Access-Control-Request-Headers": ask });
	const request = new Request(`https://api.test${path}`, { method: ask === undefined ? "POST" : "OPTIONS", headers });
	const res = await forAnySite(request, open, async () => preflight(request, env) ?? new Response("sent", { status: 201 }));
	return { status: res.status, site: res.headers.get("Access-Control-Allow-Origin"), credentials: res.headers.get("Access-Control-Allow-Credentials"), body: await res.text() };
}

test("any website can call what is open, without credentials", async () => {
	expect(await call("/forms/1/responses", "https://app.test", "content-type, x-form-session")).toEqual({ status: 204, site: "*", credentials: null, body: "" });
	expect(await call("/forms/1/responses", "https://app.test")).toEqual({ status: 201, site: "*", credentials: null, body: "sent" });
});

test("a sign-in or an app key doesn't work from another website", async () => {
	expect((await call("/forms/1/responses", "https://app.test", "authorization")).site).toBeNull();
	expect((await call("/forms/1/responses", "https://app.test", "x-api-key")).site).toBeNull();
	expect((await call("/forms/1", "https://app.test", "content-type")).site).toBeNull();
	expect((await call("/forms/1", "https://app.test")).site).toBeNull();
});

test("our own sites work as before", async () => {
	expect(await call("/forms/1/responses", "https://ours.test", "authorization")).toEqual({ status: 204, site: "https://ours.test", credentials: "true", body: "" });
});
