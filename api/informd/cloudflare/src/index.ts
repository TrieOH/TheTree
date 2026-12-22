import { WorkerEntrypoint } from "cloudflare:workers";
import { BudgetedContainer, isRoute, notFound } from "@trieoh/container-budget";
import { CachedEntrypoint, fromWebsite, gateway } from "@trieoh/container-budget/edge";
import { containerEnv } from "@trieoh/container-budget/jobs";
import { ROUTES } from "./routes";

// How many container instances share the traffic. Informd keeps no state
// between requests that matters across instances (the in-memory rate limit
// is a per-instance backstop), so any instance can serve any request.
const DO_NAME = "enam-0";
const DO_LOCATION_HINT: DurableObjectLocationHint = "enam";

function instance(env: Env) {
	return env.INFORMD.get(env.INFORMD.idFromName(DO_NAME), { locationHint: DO_LOCATION_HINT });
}

// Informd has no background jobs, so unlike the other APIs there is no
// queue, no cron and no job endpoint: the Worker only fronts the container.
export class InformdContainer extends BudgetedContainer<Env> {
	protected readonly app = "informd";
	protected readonly memoryGiB = 0.25; // lite
	defaultPort = 8080;
	// Idle time before the container sleeps; the next request cold-starts it.
	sleepAfter = "2m";

	constructor(ctx: DurableObjectState<{}>, env: Env) {
		super(ctx, env);
		this.envVars = containerEnv(env, { jobs: false });
		// Its secrets come from WSPR: WSPR_KEY is the only one it holds.
		this.entrypoint = ["/usr/local/bin/wspr", "run", "--", "./server"];
	}
}

// Reads, with Workers Caching in front (ADR-0020).
export class Cached extends CachedEntrypoint<Env> {
	protected async origin(request: Request): Promise<Response> {
		return instance(this.env).fetch(request);
	}
}

// The entrance for our own websites, reached only through a service binding.
export class Website extends WorkerEntrypoint<Env> {
	override fetch(request: Request): Promise<Response> {
		return serve(fromWebsite(request), this.env, this.ctx);
	}
}

async function serve(request: Request, env: Env, ctx: ExecutionContext): Promise<Response> {
	if (!isRoute(new URL(request.url).pathname, ROUTES)) return notFound();
	// Informd caches only its spec and problem docs, which change per
	// deploy, so no write ever purges.
	return gateway("informd", request, env, ctx, async () => instance(env).fetch(request));
}

export default {
	fetch: serve,
} satisfies ExportedHandler<Env>;
