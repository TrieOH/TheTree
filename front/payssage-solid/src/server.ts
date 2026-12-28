import { BFF_PATH } from "@trieoh/front-core/auth/bff/constants";
import { createBffHandler } from "@trieoh/front-core/auth/bff/handler";

interface Env {
  ASSETS: { fetch(request: Request): Promise<Response> };
  VITE_AUTH_API_URL: string;
  VITE_TRIEOH_AUTH_PROJECT_ID: string;
  VITE_API_URL: string;
  AUTH_SESSION_PASSWORD: string;
}

export default {
  fetch(request: Request, env: Env) {
    const url = new URL(request.url);
    if (url.pathname !== BFF_PATH) return env.ASSETS.fetch(request);
    if (request.method !== "POST") {
      return new Response(null, { status: 405, headers: { Allow: "POST" } });
    }
    const origin = request.headers.get("Origin");
    if (origin && origin !== url.origin)
      return new Response(null, { status: 403 });
    if (!request.headers.get("Content-Type")?.startsWith("application/json")) {
      return new Response(null, { status: 415 });
    }
    return createBffHandler({
      identityX: {
        baseURL: env.VITE_AUTH_API_URL,
        projectId: env.VITE_TRIEOH_AUTH_PROJECT_ID,
      },
      apiBaseURL: env.VITE_API_URL,
      session: {
        name: "payssage-solid-auth",
        password: env.AUTH_SESSION_PASSWORD,
        secure: true,
      },
    })(request);
  },
};
