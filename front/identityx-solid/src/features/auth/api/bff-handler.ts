import { createBffHandler, openBffSession } from "@trieoh/front-core/auth/bff/handler";
import type { ServerProxyRequest } from "@trieoh/front-core/auth/bff/types";

export interface BffEnv {
  AUTH_SESSION_PASSWORD: string;
  /** The IdentityX API's `Website` entrypoint (service binding). */
  IDENTITYX_API: { fetch(url: string, init: RequestInit): Promise<Response> };
}

const authPaths = new Set([
  "/auth/change-email",
  "/auth/change-email:confirm",
  "/auth/change-password",
  "/auth/deactivate",
  "/auth/forgot-password",
  "/auth/logout-all",
  "/auth/oauth-providers",
  "/auth/resend-verification",
  "/auth/reset-password",
  "/auth/verify-email",
  "/auth/identities",
  "/invitations:preview",
  "/invitations:accept-token",
  "/profiles:batch",
  ...["github", "google"].flatMap((provider) =>
    ["", "/connect", "/callback"].map((suffix) => `/auth/identities/${provider}${suffix}`),
  ),
]);

const proxyHeaders = new Set(["accept", "content-type", "traceparent", "tracestate", "x-request-id"]);

function allowProxyRequest({ path, headers }: ServerProxyRequest): boolean {
  const pathname = path.split("?", 1)[0];
  // Login, setup, refresh and password setup must use the dedicated BFF
  // operations, which keep the returned token pair out of the response body.
  if (
    !pathname ||
    !/^\/[\w@./:+%-]+$/.test(pathname) ||
    /%(?:2f|5c|2e|25)/i.test(pathname) ||
    new URL(pathname, "https://identityx.invalid").pathname !== pathname
  ) return false;
  return (
    Object.keys(headers ?? {}).every((name) => proxyHeaders.has(name.toLowerCase())) &&
    (authPaths.has(pathname) ||
      /^\/(?:actors|health|invitations|me|oauth-providers|organizations|profile-schema|profiles|projects)(?:\/|$)/.test(pathname))
  );
}

export function isSameOrigin(request: Request): boolean {
  return request.headers.get("Origin") === new URL(request.url).origin;
}

/**
 * Calls IdentityX over the service binding, naming the user's IP so logins
 * are limited per user. Only our own Workers can reach that entrypoint, so
 * the API trusts the IP without a key.
 */
function identityXFetch(request: Request, env: BffEnv) {
  return (url: string, init: RequestInit) => {
    const headers = new Headers(init.headers);
    const ip = request.headers.get("CF-Connecting-IP");
    if (ip) headers.set("X-Client-IP", ip);
    return env.IDENTITYX_API.fetch(url, { ...init, headers });
  };
}

function bffConfig(request: Request, env: BffEnv, apiURL: string) {
  return {
    identityX: { baseURL: apiURL },
    apiBaseURL: apiURL,
    // `vite dev` has no API Worker to bind to: it calls VITE_API_URL.
    ...(import.meta.env.MODE === "development" ? {} : { fetch: identityXFetch(request, env) }),
    allowProxyRequest,
    session: {
      name: "identityx-solid-auth",
      password: env.AUTH_SESSION_PASSWORD,
      secure: new URL(request.url).protocol === "https:",
    },
  };
}

export function handleBffRequest(request: Request, env: BffEnv, apiURL: string) {
  if (request.method !== "POST")
    return new Response(null, { status: 405, headers: { Allow: "POST" } });
  if (!isSameOrigin(request))
    return Response.json({ success: false, code: 403, message: "Invalid request origin" }, { status: 403 });
  if ((env.AUTH_SESSION_PASSWORD?.length ?? 0) < 32)
    return Response.json({ success: false, code: 503, message: "Session configuration unavailable" }, { status: 503 });
  return createBffHandler(bffConfig(request, env, apiURL))(request);
}

export function openIdentityXSession(request: Request, env: BffEnv, apiURL: string) {
  return openBffSession(request, bffConfig(request, env, apiURL));
}
