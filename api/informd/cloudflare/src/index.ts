import { WorkerEntrypoint } from "cloudflare:workers";
import { BudgetedContainer, isRoute, notFound } from "@trieoh/container-budget";
import { CachedEntrypoint, fromWebsite, gateway } from "@trieoh/container-budget/edge";
import { containerEnv } from "@trieoh/container-budget/jobs";
import { ROUTES } from "./routes";

// Pinned to a single Durable Object in enam, colocated with Neon.
const DO_NAME = "enam-0";
const DO_LOCATION_HINT: DurableObjectLocationHint = "enam";

function instance(env: Env) {
	return env.INFORMD.get(env.INFORMD.idFromName(DO_NAME), { locationHint: DO_LOCATION_HINT });
}

export class InformdContainer extends BudgetedContainer<Env> {
	protected readonly app = "informd";
	protected readonly memoryGiB = 0.25;
	defaultPort = 8080;
	sleepAfter = "2m";

	constructor(ctx: DurableObjectState<{}>, env: Env) {
		super(ctx, env);
		this.envVars = containerEnv(env, { jobs: false });
		this.entrypoint = ["/usr/local/bin/wspr", "run", "--", "./server"];
	}
}

export class Cached extends CachedEntrypoint<Env> {
	protected async origin(request: Request): Promise<Response> {
		return instance(this.env).fetch(request);
	}
}

// Service-binding entrypoint for first-party websites.
export class Website extends WorkerEntrypoint<Env> {
	override fetch(request: Request): Promise<Response> {
		return serve(fromWebsite(request), this.env, this.ctx);
	}
}

async function serve(request: Request, env: Env, ctx: ExecutionContext): Promise<Response> {
	if (!isRoute(new URL(request.url).pathname, ROUTES)) return notFound();
	return gateway("informd", request, env, ctx, async () => instance(env).fetch(request));
}

export default {
	fetch: serve,
} satisfies ExportedHandler<Env>;
