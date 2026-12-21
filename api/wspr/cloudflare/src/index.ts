import { getRandom } from "@cloudflare/containers";
import { BudgetedContainer, isRoute, notFound } from "@trieoh/container-budget";
import { CachedEntrypoint, gateway } from "@trieoh/container-budget/edge";
import { containerEnv } from "@trieoh/container-budget/jobs";
import { ROUTES } from "./routes";

// How many container instances share the traffic. Raise it only while any
// instance can serve any request (no state across requests that matters).
const INSTANCES = 1;

export class WsprContainer extends BudgetedContainer<Env> {
	protected readonly app = "wspr";
	protected readonly memoryGiB = 0.25; // lite
	defaultPort = 8080;
	// Idle time before the container sleeps; the next request cold-starts it.
	sleepAfter = "2m";

	constructor(ctx: DurableObjectState<{}>, env: Env) {
		super(ctx, env);
		this.envVars = containerEnv(env, { jobs: false });
	}
}

async function instance(env: Env) {
	return getRandom(env.WSPR, INSTANCES);
}

// Reads, with Workers Caching in front.
export class Cached extends CachedEntrypoint<Env> {
	protected async origin(request: Request): Promise<Response> {
		return (await instance(this.env)).fetch(request);
	}
}

export default {
	async fetch(request, env, ctx) {
		if (!isRoute(new URL(request.url).pathname, ROUTES)) return notFound();
		return gateway("wspr", request, env, ctx, async () => (await instance(env)).fetch(request));
	},
} satisfies ExportedHandler<Env>;
