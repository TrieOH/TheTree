import { WorkerEntrypoint } from "cloudflare:workers";
import { BudgetedContainer, isRoute, notFound } from "@trieoh/container-budget";
import { type AnySite, CachedEntrypoint, forAnySite, fromWebsite, gateway } from "@trieoh/container-budget/edge";
import { type Job, containerEnv, deliver, jobsOutbound, jobsSecret, runJobs, tick } from "@trieoh/container-budget/jobs";
import { ROUTES } from "./routes";

// Required by outboundByHost: the container's outbound requests are routed
// through this entrypoint.
export { ContainerProxy } from "@cloudflare/containers";

// Pinned to a single Durable Object in enam, colocated with Neon.
const DO_NAME = "enam-0";
const DO_LOCATION_HINT: DurableObjectLocationHint = "enam";

// Dead-letter queue name, as in wrangler.jsonc. It only catches jobs the
// container never answered for.
const DEAD_LETTER_QUEUE = "informd-jobs-dlq";

// How often each cron of wrangler.jsonc is. The container knows which jobs run
// then, so a new one changes nothing here.
const SCHEDULE: Record<string, string> = { "45 3 * * *": "24h" };

// Answering a form, which any website can do from its own pages. Sign-ins and
// app keys only work from our own sites and from servers.
const ANSWERING: AnySite = {
	paths: /^\/forms\/[^/]+\/(answerable|check|files|my-response|reports|responses|unfinished)$/,
	headers: ["Content-Type", "X-Request-ID", "X-Form-Link", "X-Form-Session", "X-Unfinished-Token", "X-Response-Token"],
};

function instance(env: Env) {
	return env.INFORMD.get(env.INFORMD.idFromName(DO_NAME), { locationHint: DO_LOCATION_HINT });
}

export class InformdContainer extends BudgetedContainer<Env> {
	protected readonly app = "informd";
	protected readonly memoryGiB = 0.25;
	defaultPort = 8080;
	sleepAfter = "2m";

	// Assigned in a static block, not declared as a static field: the
	// containers package registers outbound handlers through the inherited
	// `outboundByHost` setter, and a class field defines its own property
	// instead, so the handlers would never register.
	static {
		this.outboundByHost = jobsOutbound<Env>();
	}

	constructor(ctx: DurableObjectState<{}>, env: Env) {
		super(ctx, env);
		this.envVars = containerEnv(env, { jobs: true });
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
	return forAnySite(request, ANSWERING, () => gateway("informd", request, env, ctx, async () => instance(env).fetch(request)));
}

export default {
	fetch: serve,

	async queue(batch, env, ctx) {
		await runJobs(batch, ctx, {
			deliver: async (job, delivery) => deliver(instance(env), job, delivery, jobsSecret(env)),
			deadLetterQueue: DEAD_LETTER_QUEUE,
		});
	},

	async scheduled(controller, env) {
		await tick(env.JOBS, SCHEDULE, controller.cron);
	},
} satisfies ExportedHandler<Env, Job>;
