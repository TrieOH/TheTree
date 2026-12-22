import { BFF_PATH } from "@trieoh/front-core/auth/bff/constants";
import { clientIPSecret } from "@trieoh/front-core/auth/bff/core";
import { createBffHandler } from "@trieoh/front-core/auth/bff/handler";

export { BFF_PATH };

/**
 * The BFF only needs infrastructure config: IdentityX URLs, and the secret that
 * seals the session cookie. Endpoints, responses and refresh stay in the shared
 * core.
 */
export function handleBffRequest(request: Request, env: Env): Promise<Response> {
  return createBffHandler({
    identityX: {
      baseURL: env.VITE_AUTH_API_URL,
      projectId: env.VITE_TRIEOH_AUTH_PROJECT_ID,
    },
    apiBaseURL: env.VITE_API_URL,
    // Optional: unset, the BFF sends no client IP.
    clientIPSecret: clientIPSecret(env),
    session: {
      name: "informd-auth",
      password: env.AUTH_SESSION_PASSWORD,
      secure: true,
    },
  })(request);
}
