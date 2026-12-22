import { WorkerEntrypoint } from "cloudflare:workers";
import { BudgetedContainer, isRoute, notFound } from "@trieoh/container-budget";
import { CachedEntrypoint, fromWebsite, gateway, type PurgeJob } from "@trieoh/container-budget/edge";
import {
	type Job,
	containerEnv,
	deliver,
	jobsOutbound,
	jobsSecret,
	runJobs,
} from "@trieoh/container-budget/jobs";
import { ROUTES } from "./routes";

// Required by outboundByHost: the container's outbound requests are routed
// through this entrypoint.
export { ContainerProxy } from "@cloudflare/containers";

// How many container instances share the traffic. Univents keeps no state
// between requests that matters across instances (the in-memory rate limit
// is a per-instance backstop), so any instance can serve any request.
const DO_NAME = "enam-0";
const DO_LOCATION_HINT: DurableObjectLocationHint = "enam";

// Reads, with Workers Caching in front (ADR-0020).
export class Cached extends CachedEntrypoint<Env> {
	protected async origin(request: Request): Promise<Response> {
		return (await instance(this.env)).fetch(request);
	}
}

export class UniventsContainer extends BudgetedContainer<Env> {
	protected readonly app = "univents";
	protected readonly memoryGiB = 0.25; // lite
	defaultPort = 8080;
	// Idle time before the container sleeps; the next request cold-starts it.
	sleepAfter = "2m";

	// Delayed jobs (purchase expiry) keep their delay on the queue.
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
	return env.UNIVENTS.get(env.UNIVENTS.idFromName(DO_NAME), { locationHint: DO_LOCATION_HINT });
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
	return gateway("univents", request, env, ctx, async () => (await instance(env)).fetch(request), env.JOBS as Queue<PurgeJob>);
}

export default {
	fetch: serve,

	async queue(batch, env, ctx) {
		await runJobs(batch, ctx, { deliver: async (job, delivery) => deliver(await instance(env), job, delivery, jobsSecret(env)) });
	},
} satisfies ExportedHandler<Env, Job>;
