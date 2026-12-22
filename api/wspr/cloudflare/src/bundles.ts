// Keeps the last answer to each service's GET /bundle, so a service starts
// without waking WSPR or its database, and even while they're down. The
// answers are what the container sent: secrets encrypted with a key only the
// service has (ADR-0028).
//
// Every request to WSPR passes through one Durable Object, and this lives in
// its storage. So a write always gets here first, and it wipes every answer
// before WSPR sees it. Nothing has to be purged anywhere else.

const PREFIX = "bundle:";

// One per write that may still commit. While there is any, nothing is kept: it
// could be what the write is replacing. A write that never got its answer
// leaves its own behind until it expires, which is longer than WSPR can take
// to start and finish a request.
const WRITE = "bundle-write:";
const WRITE_MS = 3 * 60_000;

// Changes made straight in the database never pass here, like a restored
// backup. After this long WSPR is asked again; any write clears them sooner.
const MAX_AGE_MS = 24 * 3600_000;

// Durable Object values stop at 2 MB. Bodies are base64 JSON, so a character
// is a byte.
const MAX_LENGTH = 1024 * 1024;

// Writes that can't change a bundle. Anything not listed clears them all.
const HARMLESS = ["/admin/login", "/admin/logout"];

type Kept = { body: string; type: string; at: number };
type Storage = Pick<DurableObjectStorage, "get" | "put" | "delete" | "list" | "sync">;

export class Bundles {
	// Moves when a write starts and when it ends, so an answer read around one
	// is never kept.
	private changes = 0;

	constructor(private readonly storage: Storage) {}

	// Answers request from the kept bundles when it can. origin asks WSPR.
	async fetch(request: Request, origin: () => Promise<Response>): Promise<Response> {
		const path = new URL(request.url).pathname;
		if (request.method !== "GET" && request.method !== "HEAD") return HARMLESS.includes(path) ? origin() : this.write(origin);
		const lookup = request.headers.get("X-API-Key");
		if (request.method !== "GET" || path !== "/bundle" || !lookup) return origin();

		const before = this.changes;
		const key = PREFIX + (await sha256(lookup));
		const kept = await this.storage.get<Kept>(key);
		if (kept && Date.now() - kept.at < MAX_AGE_MS) return answer(kept, "hit");

		let res: Response;
		try {
			res = await origin();
		} catch (error) {
			if (kept && this.changes === before) return answer(kept, "stale");
			throw error;
		}
		// An old answer beats none, unless a write came in meanwhile.
		if (res.status >= 500 && kept && this.changes === before) return answer(kept, "stale");
		if (res.status !== 200) {
			if (kept && res.status < 500) await this.storage.delete(key);
			return res;
		}
		const body = await res.text();
		if (body.length <= MAX_LENGTH) {
			await this.keep(key, { body, type: res.headers.get("Content-Type") ?? "application/json", at: Date.now() }, before);
		}
		return new Response(body, res);
	}

	private async keep(key: string, kept: Kept, before: number): Promise<void> {
		const writes = await this.storage.list<number>({ prefix: WRITE });
		// No await between this check and the put, so a write can't slip in.
		if (this.changes !== before || [...writes.values()].some((until) => Date.now() < until)) return;
		await this.storage.put(key, kept);
	}

	private async write(origin: () => Promise<Response>): Promise<Response> {
		this.changes++;
		const mark = WRITE + crypto.randomUUID();
		try {
			await this.storage.put(mark, Date.now() + WRITE_MS);
			for (const key of (await this.storage.list({ prefix: PREFIX })).keys()) await this.storage.delete(key);
			for (const [key, until] of await this.storage.list<number>({ prefix: WRITE })) {
				if (until <= Date.now()) await this.storage.delete(key);
			}
			// On disk before WSPR sees the write. If this fails, so does the write.
			await this.storage.sync();
			const res = await origin();
			// Below 500, WSPR answered and the write is over. Anything else may
			// still be running.
			if (res.status < 500) await this.storage.delete(mark);
			return res;
		} finally {
			this.changes++;
		}
	}
}

function answer(kept: Kept, how: "hit" | "stale"): Response {
	return new Response(kept.body, {
		headers: { "Content-Type": kept.type, "Cache-Control": "private, no-store", "Wspr-Cache": how },
	});
}

// The lookup value itself is never stored: it's what fetches a bundle.
async function sha256(text: string): Promise<string> {
	const hash = await crypto.subtle.digest("SHA-256", new TextEncoder().encode(text));
	return Array.from(new Uint8Array(hash), (b) => b.toString(16).padStart(2, "0")).join("");
}
