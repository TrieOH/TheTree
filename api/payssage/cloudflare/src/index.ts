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

// How many container instances share the traffic. Payssage keeps no state
// between requests that matters across instances (the in-memory rate limit
// is a per-instance backstop), so any instance can serve any request.
const DO_NAME = "enam-0";
const DO_LOCATION_HINT: DurableObjectLocationHint = "enam";

// Queue names, as in wrangler.jsonc. Retries, backoff and the give-up of a
// dead webhook.deliver are the container's (internal/jobs); the dead-letter
// queue only catches jobs the container never answered for.
const DEAD_LETTER_QUEUE = "payssage-jobs-dlq";

// Periodic jobs by cron, mirroring jobs.Periodic in internal/jobs/jobs.go.
// Keep these crons and wrangler.jsonc's triggers in step with it.
const PERIODIC: Record<string, string[]> = {
	"0 */6 * * *": ["webhook.redrive"],
};

// webhook.redrive only finds deliveries whose enqueue was lost, and a
// delivery is only written while the container handles a write request or
// a job. The Worker records when it last passed one on, and the cron skips
// the redrive (and the wake) when nothing happened since the previous one.
// The margin covers the sweep's own 2-minute redriveAfter and KV lag.
const LAST_WRITE = "payssage:lastWrite";
const LAST_REDRIVE = "payssage:lastRedrive";
const REDRIVE_MARGIN_MS = 15 * 60_000;
const REDRIVE_KIND = "webhook.redrive";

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
	// Idle time before the container sleeps; the next request cold-starts it.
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

// The entrance for our own websites, reached only through a service binding.
export class Website extends WorkerEntrypoint<Env> {
	override fetch(request: Request): Promise<Response> {
		return serve(fromWebsite(request), this.env, this.ctx);
	}
}

async function serve(request: Request, env: Env, ctx: ExecutionContext): Promise<Response> {
	const { pathname } = new URL(request.url);
	if (!isRoute(pathname, ROUTES)) return notFound();
	if (!READS.has(request.method)) markWrite(env, ctx);
	// Payssage caches only its spec and problem docs, which change per
	// deploy, so no write ever purges.
	return gateway("payssage", request, env, ctx, async () => (await instance(env)).fetch(request));
}

export default {
	fetch: serve,

	async queue(batch, env, ctx) {
		if (batch.messages.some((m) => m.body.kind !== REDRIVE_KIND)) markWrite(env, ctx);
		await runJobs(batch, ctx, {
			deliver: async (job, delivery) => deliver(await instance(env), job, delivery, jobsSecret(env)),
			deadLetterQueue: DEAD_LETTER_QUEUE,
		});
	},

	async scheduled(controller, env) {
		let kinds = periodicJobs(PERIODIC, controller.cron);
		if (kinds.includes(REDRIVE_KIND)) {
			if (await redriveNeeded(env)) {
				await env.BUDGET.put(LAST_REDRIVE, String(Date.now()));
			} else {
				kinds = kinds.filter((k) => k !== REDRIVE_KIND);
			}
		}
		await enqueue(env.JOBS, kinds);
	},
} satisfies ExportedHandler<Env, Job>;
