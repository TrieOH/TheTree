import { WorkerEntrypoint } from "cloudflare:workers";
import { BudgetedContainer, isRoute, notFound } from "@trieoh/container-budget";
import { CachedEntrypoint, fromWebsite, gateway } from "@trieoh/container-budget/edge";
import {
	type Job,
	containerEnv,
	deliver,
	enqueue,
	jobsOutbound,
	jobsSecret,
	periodicJobs,
	runJobs,
} from "@trieoh/container-budget/jobs";
import { ROUTES } from "./routes";

// Required by outboundByHost: the container's outbound requests are routed
// through this entrypoint.
export { ContainerProxy } from "@cloudflare/containers";

// Pinned to a single Durable Object in enam, colocated with Neon.
const DO_NAME = "enam-0";
const DO_LOCATION_HINT: DurableObjectLocationHint = "enam";

// Dead-letter queue name, as in wrangler.jsonc. Retries, backoff and the
// give-up of a dead webhook.deliver are the container's (internal/jobs); the
// dead-letter queue only catches jobs the container never answered for.
const DEAD_LETTER_QUEUE = "payssage-jobs-dlq";

// Periodic jobs by cron, mirroring jobs.Periodic in internal/jobs/jobs.go.
// Keep these crons and wrangler.jsonc's triggers in step with it.
const PERIODIC: Record<string, string[]> = {
	"0 */6 * * *": ["webhook.redrive", "payment.sweep", "sandbox.cleanup", "sellers.seal", "audit.cleanup", "deletion.erase", "accounts.check", "webhook.forget"],
};

const SWEEPS = new Set(Object.values(PERIODIC).flat());

// The sweeps only find work a write request or a job left behind, like a
// delivery whose enqueue was lost. The Worker records when it last passed one
// on, and the cron skips the sweeps (and the wake) when nothing happened
// since the previous one.
// The margin covers the sweep's own 2-minute redriveAfter and KV lag.
const LAST_WRITE = "payssage:lastWrite";
const LAST_REDRIVE = "payssage:lastRedrive";
const REDRIVE_MARGIN_MS = 15 * 60_000;

// A write is recorded at most this often per isolate.
const MARK_EVERY_MS = 60_000;
let lastMark = 0;

function markWrite(env: Env, ctx: ExecutionContext): void {
	const now = Date.now();
	if (now - lastMark < MARK_EVERY_MS) return;
	lastMark = now;
	ctx.waitUntil(env.BUDGET.put(LAST_WRITE, String(now)).catch((err) => console.error("mark write", err)));
}

// True when a write since the previous redrive could have lost an enqueue.
async function redriveNeeded(env: Env): Promise<boolean> {
	const [write, redrive] = await Promise.all([env.BUDGET.get(LAST_WRITE), env.BUDGET.get(LAST_REDRIVE)]);
	if (redrive === null) return true;
	return Number(write) >= Number(redrive) - REDRIVE_MARGIN_MS;
}

const READS = new Set(["GET", "HEAD", "OPTIONS"]);

// Reads, with Workers Caching in front (ADR-0020).
export class Cached extends CachedEntrypoint<Env> {
	protected async origin(request: Request): Promise<Response> {
		return (await instance(this.env)).fetch(request);
	}
}

export class PayssageContainer extends BudgetedContainer<Env> {
	protected readonly app = "payssage";
	protected readonly memoryGiB = 0.25; // lite
	defaultPort = 8080;
	sleepAfter = "2m";

	// Assigned in a static block, not declared as a static field: the
	// containers package registers outbound handlers through the inherited
	// `outboundByHost` setter, and a class field defines its own property
	// instead, so the handlers never registered and every enqueue went to
	// the internet (530).
	static {
		this.outboundByHost = jobsOutbound<Env>();
	}

	constructor(ctx: DurableObjectState<{}>, env: Env) {
		super(ctx, env);
		this.envVars = containerEnv(env, { jobs: true });
	}
}

async function instance(env: Env) {
	return env.PAYSSAGE.get(env.PAYSSAGE.idFromName(DO_NAME), { locationHint: DO_LOCATION_HINT });
}

// The fake MercadoPago that sandbox wallets use. Its pages and API aren't in
// the spec, so ROUTES doesn't have them.
const SANDBOX = "/sandbox/mercadopago/";

// The entrance for our own websites, reached only through a service binding.
export class Website extends WorkerEntrypoint<Env> {
	override fetch(request: Request): Promise<Response> {
		return serve(fromWebsite(request), this.env, this.ctx);
	}
}

async function serve(request: Request, env: Env, ctx: ExecutionContext): Promise<Response> {
	const { pathname } = new URL(request.url);
	if (!isRoute(pathname, ROUTES) && !pathname.startsWith(SANDBOX)) return notFound();
	if (!READS.has(request.method)) markWrite(env, ctx);
	// Payssage caches only its spec and problem docs, which change per
	// deploy, so no write ever purges.
	return gateway("payssage", request, env, ctx, async () => (await instance(env)).fetch(request));
}

export default {
	fetch: serve,

	async queue(batch, env, ctx) {
		if (batch.messages.some((m) => !SWEEPS.has(m.body.kind))) markWrite(env, ctx);
		await runJobs(batch, ctx, {
			deliver: async (job, delivery) => deliver(await instance(env), job, delivery, jobsSecret(env)),
			deadLetterQueue: DEAD_LETTER_QUEUE,
		});
	},

	async scheduled(controller, env) {
		if (!(await redriveNeeded(env))) return;
		await env.BUDGET.put(LAST_REDRIVE, String(Date.now()));
		await enqueue(env.JOBS, periodicJobs(PERIODIC, controller.cron));
	},
} satisfies ExportedHandler<Env, Job>;
