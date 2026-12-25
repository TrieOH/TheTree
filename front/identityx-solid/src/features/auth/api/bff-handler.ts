import type { ApiBinding } from "@trieoh/front-core/auth/bff/core";
import { createBffHandler, openBffSession } from "@trieoh/front-core/auth/bff/handler";
import type { ServerProxyRequest } from "@trieoh/front-core/auth/bff/types";

export interface BffEnv {
  AUTH_SESSION_PASSWORD: string;
  /** The IdentityX API's `Website` entrypoint (service binding). */
  IDENTITYX_API: ApiBinding;
}

const authPaths = new Set([
  "/.well-known/jwks.json",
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
  "/directory/projects",
  "/reports",
  "/support-email:confirm",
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
      /^\/(?:actors|health|invitations|legal-documents|me|oauth-providers|organizations|profile-schema|profiles|projects|transfers)(?:\/|$)/.test(pathname))
  );
}

export function isSameOrigin(request: Request): boolean {
  return request.headers.get("Origin") === new URL(request.url).origin;
}

function bffConfig(request: Request, env: BffEnv, apiURL: string) {
  return {
    identityX: { baseURL: apiURL },
    apiBaseURL: apiURL,
    // `vite dev` has no API Worker to bind to: it calls VITE_API_URL.
    bindings:
      import.meta.env.MODE === "development"
        ? undefined
        : { identityX: env.IDENTITYX_API, api: env.IDENTITYX_API },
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
