import { WorkerEntrypoint } from "cloudflare:workers";
import { BudgetedContainer, isRoute, notFound } from "@trieoh/container-budget";
import { CachedEntrypoint, fromWebsite, gateway } from "@trieoh/container-budget/edge";
import {
	type Job,
	containerEnv,
	deliver,
	jobsOutbound,
	jobsSecret,
	isScheduled,
	runJobs,
	tick,
} from "@trieoh/container-budget/jobs";
import { ROUTES } from "./routes";

// Required by outboundByHost: the container's outbound requests are routed
// through this entrypoint.
export { ContainerProxy } from "@cloudflare/containers";

// Pinned to a single Durable Object in enam, colocated with Neon.
const DO_NAME = "enam-0";
const DO_LOCATION_HINT: DurableObjectLocationHint = "enam";

// Dead-letter queue name, as in wrangler.jsonc. Retries, backoff and the
// give-up of a dead webhook.deliver are the container's (features/webhook_deliveries); the
// dead-letter queue only catches jobs the container never answered for.
const DEAD_LETTER_QUEUE = "payssage-jobs-dlq";

// How often each cron of wrangler.jsonc is. The container knows which jobs run
// then, so a new one changes nothing here.
const SWEEP_CRON = "0 */6 * * *";
const SCHEDULE: Record<string, string> = { [SWEEP_CRON]: "6h", "30 3 * * *": "24h" };

// The jobs of every 6 hours only find work a write request or a job left
// behind, like a delivery whose enqueue was lost. The Worker records when it
// last passed one on, and that cron does nothing (and wakes nobody) when
// nothing happened since the previous one. The daily jobs go by the calendar,
// so they always run.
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
		if (batch.messages.some((m) => !isScheduled(m.body))) markWrite(env, ctx);
		await runJobs(batch, ctx, {
			deliver: async (job, delivery) => deliver(await instance(env), job, delivery, jobsSecret(env)),
			deadLetterQueue: DEAD_LETTER_QUEUE,
		});
	},

	async scheduled(controller, env) {
		if (controller.cron === SWEEP_CRON) {
			if (!(await redriveNeeded(env))) return;
			await env.BUDGET.put(LAST_REDRIVE, String(Date.now()));
		}
		await tick(env.JOBS, SCHEDULE, controller.cron);
	},
} satisfies ExportedHandler<Env, Job>;
