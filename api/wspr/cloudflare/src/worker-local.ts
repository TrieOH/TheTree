interface Env {
	DB: D1Database;
	ORIGIN_URL: string;
	EDGE_SECRET: string;
}

interface BundleRow {
	key_id: string | null;
	version: number;
	fenced_version: number;
	revoked: number;
	nonce: string | null;
	ciphertext: string | null;
}

interface FenceItem {
	lookup_hash: string;
	fenced_version: number;
	revoked: boolean;
}

interface PushItem {
	lookup_hash: string;
	key_id: string;
	version: number;
	nonce: string;
	ciphertext: string;
}

const enc = new TextEncoder();

async function deriveLookupHash(rawKey: string): Promise<string> {
	const keyMaterial = await crypto.subtle.importKey(
		"raw",
		enc.encode(rawKey),
		{ name: "HKDF" },
		false,
		["deriveBits"],
	);
	const bits = await crypto.subtle.deriveBits(
		{
			name: "HKDF",
			hash: "SHA-256",
			salt: new Uint8Array(0),
			info: enc.encode("wspr:key-lookup:v1"),
		},
		keyMaterial,
		256,
	);
	return [...new Uint8Array(bits)].map((b) => b.toString(16).padStart(2, "0")).join("");
}

function checkEdgeSecret(req: Request, env: Env): boolean {
	return req.headers.get("X-Edge-Secret") === env.EDGE_SECRET;
}

export default {
	async fetch(request: Request, env: Env): Promise<Response> {
		const url = new URL(request.url);

		// Internal edge fence endpoint (called by Go before Postgres commit).
		if (request.method === "POST" && url.pathname === "/_edge/fence") {
			if (!checkEdgeSecret(request, env)) {
				return Response.json({ error: "unauthorized" }, { status: 401 });
			}
			const body = (await request.json()) as { items?: FenceItem[] };
			const items = body.items ?? [];
			if (items.length === 0) {
				return Response.json({ ok: true, count: 0 });
			}
			const stmts = items.map((it) =>
				env.DB.prepare(
					`INSERT INTO edge_bundles (lookup_hash, version, fenced_version, revoked, updated_at)
					 VALUES (?1, 0, ?2, ?3, datetime('now'))
					 ON CONFLICT(lookup_hash) DO UPDATE SET
					   fenced_version = MAX(edge_bundles.fenced_version, excluded.fenced_version),
					   revoked = MAX(edge_bundles.revoked, excluded.revoked),
					   updated_at = datetime('now')`,
				).bind(it.lookup_hash, it.fenced_version, it.revoked ? 1 : 0),
			);
			await env.DB.batch(stmts);
			return Response.json({ ok: true, count: items.length });
		}

		// Internal edge push endpoint (called by Go after Postgres commit or on refill).
		if (request.method === "POST" && url.pathname === "/_edge/push") {
			if (!checkEdgeSecret(request, env)) {
				return Response.json({ error: "unauthorized" }, { status: 401 });
			}
			const body = (await request.json()) as { items?: PushItem[] };
			const items = body.items ?? [];
			if (items.length === 0) {
				return Response.json({ ok: true, count: 0 });
			}
			const stmts = items.map((it) =>
				env.DB.prepare(
					`INSERT INTO edge_bundles (lookup_hash, key_id, version, fenced_version, revoked, nonce, ciphertext, updated_at)
					 VALUES (?1, ?2, ?3, 0, 0, ?4, ?5, datetime('now'))
					 ON CONFLICT(lookup_hash) DO UPDATE SET
					   key_id = excluded.key_id,
					   version = excluded.version,
					   nonce = excluded.nonce,
					   ciphertext = excluded.ciphertext,
					   updated_at = datetime('now')
					 WHERE edge_bundles.revoked = 0
					   AND excluded.version >= edge_bundles.fenced_version
					   AND excluded.version > edge_bundles.version`,
				).bind(it.lookup_hash, it.key_id, it.version, it.nonce, it.ciphertext),
			);
			await env.DB.batch(stmts);
			return Response.json({ ok: true, count: items.length });
		}

		// Public bundle lookup: try D1 first, fall back to Go on miss or fence.
		if (request.method === "GET" && url.pathname === "/bundle") {
			const rawKey = request.headers.get("X-API-Key") ?? "";
			if (!rawKey) {
				return Response.json(
					{ status: 401, title: "Unauthenticated", detail: "missing X-API-Key" },
					{ status: 401 },
				);
			}
			const lookupHash = await deriveLookupHash(rawKey);
			const row = await env.DB.prepare(
				`SELECT key_id, version, fenced_version, revoked, nonce, ciphertext
				 FROM edge_bundles WHERE lookup_hash = ?1`,
			)
				.bind(lookupHash)
				.first<BundleRow>();

			if (row) {
				if (row.revoked === 1) {
					return Response.json(
						{ status: 401, title: "Invalid API Key", detail: "service key revoked" },
						{ status: 401, headers: { "X-WSPR-Edge": "REVOKED" } },
					);
				}
				if (
					row.version > 0 &&
					row.version >= row.fenced_version &&
					row.key_id &&
					row.nonce &&
					row.ciphertext
				) {
					return Response.json(
						{
							key_id: row.key_id,
							version: row.version,
							nonce: row.nonce,
							ciphertext: row.ciphertext,
						},
						{ status: 200, headers: { "X-WSPR-Edge": "HIT" } },
					);
				}
			}

			// Miss or fenced -> forward to Go origin.
			try {
				const originResp = await fetch(`${env.ORIGIN_URL}/bundle`, {
					method: "GET",
					headers: { "X-API-Key": rawKey },
				});
				const headers = new Headers(originResp.headers);
				headers.set("X-WSPR-Edge", row ? "FENCED-MISS" : "MISS");
				return new Response(originResp.body, {
					status: originResp.status,
					headers,
				});
			} catch (err) {
				return Response.json(
					{ status: 503, title: "Origin Unavailable", detail: String(err) },
					{ status: 503, headers: { "X-WSPR-Edge": "ORIGIN-ERROR" } },
				);
			}
		}

		// Forward all other API routes to Go origin.
		const target = `${env.ORIGIN_URL}${url.pathname}${url.search}`;
		return fetch(target, {
			method: request.method,
			headers: request.headers,
			body: request.method === "GET" || request.method === "HEAD" ? undefined : request.body,
		});
	},
} satisfies ExportedHandler<Env>;
