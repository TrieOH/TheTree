import { BudgetedContainer, isRoute, notFound } from "@trieoh/container-budget";
import { CachedEntrypoint, gateway } from "@trieoh/container-budget/edge";
import { containerEnv } from "@trieoh/container-budget/jobs";
import { Bundles } from "./bundles";
import { ROUTES } from "./routes";

// One instance: the admin login limit is counted in its memory.
const DO_NAME = "enam-0";
const DO_LOCATION_HINT: DurableObjectLocationHint = "enam";

function instance(env: Env) {
	return env.WSPR.get(env.WSPR.idFromName(DO_NAME), { locationHint: DO_LOCATION_HINT });
}

export class WsprContainer extends BudgetedContainer<Env> {
	protected readonly app = "wspr";
	protected readonly memoryGiB = 0.25; // lite
	defaultPort = 8080;
	// Idle time before the container sleeps; the next request cold-starts it.
	sleepAfter = "2m";
	private readonly bundles = new Bundles(this.ctx.storage);

	constructor(ctx: DurableObjectState<{}>, env: Env) {
		super(ctx, env);
		this.envVars = containerEnv(env, { jobs: false });
	}

	// The kept bundles come first, so they also work with the container asleep,
	// broken or over budget.
	override async fetch(request: Request): Promise<Response> {
		return this.bundles.fetch(request, () => super.fetch(request));
	}
}

// Reads, with Workers Caching in front.
export class Cached extends CachedEntrypoint<Env> {
	protected async origin(request: Request): Promise<Response> {
		return instance(this.env).fetch(request);
	}
}

export default {
	async fetch(request, env, ctx) {
		if (!isRoute(new URL(request.url).pathname, ROUTES)) return notFound();
		return gateway("wspr", request, env, ctx, async () => instance(env).fetch(request));
	},
} satisfies ExportedHandler<Env>;
