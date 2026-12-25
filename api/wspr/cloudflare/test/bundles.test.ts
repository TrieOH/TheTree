import { beforeEach, expect, setSystemTime, test } from "bun:test";
import { Bundles } from "../src/bundles";

const HOUR = 3600_000;
let stored: Map<string, unknown>;
let secret: string;
let asked: number;
let bundles: Bundles;

const storage = {
	get: async (k: string) => stored.get(k),
	put: async (k: string, v: unknown) => void stored.set(k, v),
	delete: async (k: string) => stored.delete(k),
	list: async ({ prefix }: { prefix: string }) => new Map([...stored].filter(([k]) => k.startsWith(prefix))),
	sync: async () => {},
};
// A new one over the same storage is what's left after the object restarts.
const restarted = () => new Bundles(storage as never);

const wspr = async () => {
	asked++;
	return Response.json({ bundle: secret });
};
const down = async (): Promise<Response> => {
	asked++;
	throw new Error("container is gone");
};
const read = (from = wspr as () => Promise<Response>, key = "lookup-a") =>
	bundles.fetch(new Request("https://wspr.test/bundle", { headers: { "X-API-Key": key } }), from);
const write = (to: () => Promise<Response>, method = "PUT") => bundles.fetch(new Request("https://wspr.test/secrets", { method }), to);
const change = (to: string) =>
	write(async () => {
		secret = to;
		return new Response(null, { status: 204 });
	});
const value = async (res: Response) => ((await res.json()) as { bundle: string }).bundle;
function gate() {
	let open!: () => void;
	const wait = new Promise<void>((resolve) => (open = resolve));
	return { wait, open };
}
const settle = () => new Promise((resolve) => setImmediate(resolve));

beforeEach(() => {
	setSystemTime(new Date("2026-12-22T12:00:00Z"));
	stored = new Map();
	secret = "old";
	asked = 0;
	bundles = restarted();
});

test("a second start doesn't ask WSPR, also after a restart", async () => {
	await read();
	bundles = restarted();
	const res = await read(down);
	expect(await value(res)).toBe("old");
	expect(res.headers.get("Wspr-Cache")).toBe("hit");
	expect(res.headers.get("Cache-Control")).toBe("private, no-store");
	expect(asked).toBe(1);
});

test("each key has its own answer, and the lookup value isn't stored", async () => {
	await read();
	secret = "other";
	expect(await value(await read(wspr, "lookup-b"))).toBe("other");
	expect(await value(await read())).toBe("old");
	expect(JSON.stringify([...stored])).not.toContain("lookup-");
});

test("a changed secret is served at once, then kept", async () => {
	await read();
	await change("new");
	expect(await value(await read())).toBe("new");
	expect(await value(await read(down))).toBe("new");
});

test("a revoked key stops working at once, even with WSPR down after", async () => {
	await read();
	await write(async () => new Response(null, { status: 204 }), "DELETE");
	expect((await read(async () => new Response(null, { status: 401 }))).status).toBe(401);
	expect(read(down)).rejects.toThrow();
});

test("the answers are gone before WSPR sees the write", async () => {
	await read();
	await write(async () => {
		expect([...stored.keys()].filter((k) => k.startsWith("bundle:"))).toEqual([]);
		return new Response();
	});
});

test("an answer read before a write that finished first isn't kept", async () => {
	const slow = gate();
	const reading = read(async () => {
		const res = Response.json({ bundle: secret });
		await slow.wait;
		return res;
	});
	await settle();
	await change("new");
	slow.open();
	await reading;
	expect(await value(await read())).toBe("new");
});

test("an answer read during a write isn't kept", async () => {
	const slow = gate();
	const writing = write(async () => {
		await slow.wait;
		secret = "new";
		return new Response();
	});
	await settle();
	expect(await value(await read())).toBe("old");
	slow.open();
	await writing;
	expect(await value(await read())).toBe("new");
});

test("a write with no answer blocks keeping until it can't commit, whatever other writes do", async () => {
	expect(write(down)).rejects.toThrow();
	await settle();
	await change("other");
	bundles = restarted();
	await read();
	secret = "late";
	expect(await value(await read())).toBe("late");
	setSystemTime(new Date(Date.now() + 4 * 60_000));
	await read();
	expect(await value(await read(down))).toBe("late");
	await change("newer");
	expect([...stored.keys()]).toEqual([]);
});

test("a 5xx to a write counts as no answer", async () => {
	await write(async () => new Response(null, { status: 503 }));
	await read();
	secret = "late";
	expect(await value(await read())).toBe("late");
});

test("after a day WSPR is asked again, and an old answer covers for it when it's down", async () => {
	await read();
	setSystemTime(new Date(Date.now() + 25 * HOUR));
	const res = await read(down);
	expect(await value(res)).toBe("old");
	expect(res.headers.get("Wspr-Cache")).toBe("stale");
	expect(await value(await read(async () => new Response(null, { status: 503 })))).toBe("old");
	secret = "new";
	expect(await value(await read())).toBe("new");
	expect(await value(await read(down))).toBe("new");
});

test("a refused key loses its old answer", async () => {
	await read();
	setSystemTime(new Date(Date.now() + 25 * HOUR));
	await read(async () => new Response(null, { status: 401 }));
	expect(read(down)).rejects.toThrow();
});

test("an old answer isn't used if a write came in while WSPR was failing", async () => {
	await read();
	setSystemTime(new Date(Date.now() + 25 * HOUR));
	const slow = gate();
	const reading = read(async () => {
		await slow.wait;
		return new Response(null, { status: 503 });
	});
	await settle();
	await change("new");
	slow.open();
	expect((await reading).status).toBe(503);
});

test("refusals and other routes aren't kept", async () => {
	await read(async () => new Response(null, { status: 401 }));
	expect(await value(await read())).toBe("old");
	const list = () => bundles.fetch(new Request("https://wspr.test/projects", { headers: { "X-API-Key": "lookup-a" } }), wspr);
	await list();
	await list();
	expect(asked).toBe(3);
});

test("logging in or out keeps the answers", async () => {
	await read();
	for (const path of ["/admin/login", "/admin/logout"]) {
		await bundles.fetch(new Request(`https://wspr.test${path}`, { method: "POST" }), async () => new Response());
	}
	expect(await value(await read(down))).toBe("old");
});
