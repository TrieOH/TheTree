import { beforeEach, expect, mock, test } from "bun:test";

// The library's container, reduced to what BudgetedContainer calls.
const waits: object[] = [];
mock.module("cloudflare:workers", () => ({ WorkerEntrypoint: class {} }));
mock.module("@cloudflare/containers", () => ({
	Container: class {
		constructor(
			public ctx: unknown,
			public env: unknown,
		) {}
		async fetch() {
			starts++;
			return new Response("ok");
		}
		async startAndWaitForPorts(args: object) {
			waits.push(args);
		}
	},
}));
const { BudgetedContainer, LIMIT_GIB_SECONDS, cycleStart } = await import("./index");

let starts = 0;
let kv: Map<string, string>;
let release: () => void;
let gate: Promise<void>;
let background: Promise<unknown>[];
let stored: Map<string, unknown>;

// A sleeping container. A new one over the same storage is what a request
// meets after the Durable Object was evicted.
function container() {
	const storage = {
		get: async (k: string) => stored.get(k),
		put: async (k: string, v: unknown) => void stored.set(k, v),
		delete: async (k: string) => stored.delete(k),
	};
	const ctx = { storage, container: { running: false }, waitUntil: (p: Promise<unknown>) => void background.push(p) };
	const env = {
		BUDGET: {
			get: async (k: string) => {
				await gate;
				return kv.get(k) ?? null;
			},
			put: async (k: string, v: string) => void kv.set(k, v),
		},
	};
	class Api extends (BudgetedContainer as unknown as new (ctx: unknown, env: unknown) => { fetch(r: Request): Promise<Response>; startAndWaitForPorts(...args: unknown[]): Promise<void> }) {
		app = "identityx";
		memoryGiB = 0.25;
	}
	return new Api(ctx, env);
}

const request = () => new Request("https://api.test/");
const spend = (seconds: number) => kv.set(`awake:${cycleStart(new Date())}:payssage`, String(seconds));

beforeEach(() => {
	starts = 0;
	kv = new Map();
	stored = new Map();
	background = [];
	waits.length = 0;
	gate = Promise.resolve();
	release = () => {};
});

test("a start doesn't wait for the budget read", async () => {
	gate = new Promise((resolve) => (release = resolve));
	const res = await container().fetch(request()); // hangs here if it waits
	expect(res.status).toBe(200);
	release();
	await Promise.all(background);
});

test("a spent pool refuses every start after the one that found it", async () => {
	spend(LIMIT_GIB_SECONDS);
	expect((await container().fetch(request())).status).toBe(200);
	await Promise.all(background);
	for (let i = 0; i < 5; i++) {
		expect((await container().fetch(request())).status).toBe(503);
	}
	expect(starts).toBe(1);
});

test("starts come back when the next cycle has budget", async () => {
	stored.set("budget:spent", true);
	expect((await container().fetch(request())).status).toBe(200);
	expect(stored.get("budget:spent")).toBe(false);
});

test("a failed budget read doesn't fail the request, unless the pool was spent", async () => {
	gate = Promise.reject(new Error("KV is down"));
	gate.catch(() => {});
	expect((await container().fetch(request())).status).toBe(200);
	await Promise.all(background);
	stored.set("budget:spent", true);
	await expect(container().fetch(request())).rejects.toThrow("KV is down");
	expect(starts).toBe(1);
});

test("a start polls every 50 ms and keeps the caller's options", async () => {
	const abort = new AbortController().signal;
	await container().startAndWaitForPorts(8080, { abort });
	await container().startAndWaitForPorts({ ports: 8080, cancellationOptions: { waitInterval: 10 } });
	expect(waits).toEqual([
		{ ports: 8080, cancellationOptions: { waitInterval: 50, abort }, startOptions: undefined },
		{ ports: 8080, cancellationOptions: { waitInterval: 10 } },
	]);
});
