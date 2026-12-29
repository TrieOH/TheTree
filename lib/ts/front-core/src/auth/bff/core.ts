import * as Predicate from "effect/Predicate";
import { readFailure } from "@trieoh/api-client/wire";
import type { AuthTokens, TokenClaims, TokenSubject } from "@trieoh/identityx-sdk-ts";
import type {
  IdentityProblem,
  BffIntrospectResponse,
  ServerAuthResult,
  ServerOperationResult,
  ServerProxyRequest,
  ServerProxyResult,
  ServerSessionSnapshot,
  SerializableValue,
  IdentityXTransportLogEvent,
} from "./types";

/**
 * Server-managed IdentityX session, resolved per request. The BFF only knows
 * how to read and write tokens through this, so the runtime stays swap-
 * pable: TanStack Start's `useSession` today, a signed cookie on a Worker.
 */
export interface BffSession {
  read(): { tokens?: AuthTokens } | null;
  write(tokens: AuthTokens): void | Promise<void>;
  clear(): void | Promise<void>;
}

export interface ApiBinding {
  fetch(url: string, init: RequestInit): Promise<Response>;
}

export interface BffBindings {
  identityX: ApiBinding;
  /** The API at `apiBaseURL`. */
  api: ApiBinding;
}

export interface IdentityXBffConfig {
  identityX: {
    baseURL: string;
    projectId?: string;
  };
  apiBaseURL: string;
  /**
   * How long the server waits for an upstream before giving up on a read, in
   * ms (default {@link DEFAULT_READ_TIMEOUT_MS}). Only idempotent reads are
   * cut short: a refresh or a write that is aborted may already have taken
   * effect upstream (the refresh token is single-use), so those run to
   * completion. Pass `0` to disable.
   */
  readTimeoutMs?: number;
  /**
   * Resolved per operation, never cached: each request must get its own
   * session, otherwise tokens leak across callers.
   */
  session: () => BffSession | Promise<BffSession>;
  /** Also per call: the proxy checks the origin of the incoming request. */
  request: () => Request;
  /**
   * Service bindings to our APIs' `Website` entrypoints. Calls go through them
   * and name the user's IP, so the APIs rate limit per user instead of every
   * user of the front sharing the Worker's address. Unset (local dev), calls
   * go over the network and name no IP.
   */
  bindings?: BffBindings;
  allowProxyRequest?: (input: ServerProxyRequest) => boolean;
  observability?: {
    log?: (event: IdentityXTransportLogEvent) => void;
    logSuccesses?: boolean;
  };
}

type TokenResolution =
  | { success: true; tokens: AuthTokens }
  | { success: false; error: ServerAuthResult; sessionInvalid: boolean; sessionDead?: boolean };

/**
 * Refresh refusals that no later request can turn around: the token or the key
 * that signed it is gone for good. `token-revoked` is left out on purpose: it is
 * also what the loser of a concurrent refresh gets, and clearing its cookie
 * would log out the winner's fresh session in the same browser.
 */
const deadSessionProblems = new Set([
  "invalid-token",
  "outdated-token",
  "signing-key-retired",
  "signing-key-revoked",
  "token-expired",
]);

/** The slug of a problem answer: the last segment of its `type`. */
async function problemSlug(response: Response): Promise<string | undefined> {
  try {
    const body: unknown = await response.json();
    const type = (body as { type?: unknown } | null)?.type;
    return typeof type === "string" ? type.split("/").pop() : undefined;
  } catch {
    return undefined;
  }
}

/** What a Backend answered: the payload on success, else the error's code and message. */
interface Answer<T> extends IdentityProblem {
  data?: T;
  message?: string;
  error_id?: string;
}

/**
 * Generous on purpose: the browser gives up on a read after a few seconds on
 * its own, so this only exists to stop a hung upstream from pinning the server
 * request (and its isolate) open indefinitely.
 */
export const DEFAULT_READ_TIMEOUT_MS = 20_000;

const isSafeMethod = (method: string) => method === "GET" || method === "HEAD";

const isTimeout = (error: unknown) =>
  error instanceof Error && (error.name === "TimeoutError" || error.name === "AbortError");

function joinURL(base: string, path: string): string {
  return `${base.replace(/\/$/, "")}/${path.replace(/^\//, "")}`;
}

function defaultBffLogger(event: IdentityXTransportLogEvent): void {
  const method = event.success ? "info" : "error";
  console[method]("[identityx-bff]", event);
}

function decodeClaims(token: string): TokenClaims | null {
  try {
    const payload = token.split(".")[1];
    if (!payload) return null;
    const base64 = payload.replace(/-/g, "+").replace(/_/g, "/");
    const padded = base64.padEnd(Math.ceil(base64.length / 4) * 4, "=");
    return JSON.parse(atob(padded)) as TokenClaims;
  } catch {
    return null;
  }
}

function getProfile(
  tokens?: AuthTokens,
  options: { allowExpired?: boolean } = {},
): TokenSubject | null {
  if (!tokens) return null;
  const claims = decodeClaims(tokens.access_token);
  if (
    !claims ||
    (!options.allowExpired && claims.exp * 1000 <= Date.now())
  )
    return null;
  const hasPassword =
    tokens.has_password ??
    (claims.subject.password_setup_required ? false : undefined);
  return hasPassword === undefined
    ? claims.subject
    : { ...claims.subject, has_password: hasPassword };
}

function normalize<T>(response: Response, answer: Answer<T>): ServerProxyResult<T> {
  return {
    ...answer,
    success: response.ok,
    code: response.status,
  };
}

async function readAnswer<T>(response: Response): Promise<Answer<T>> {
  if (response.status === 204 || response.body === null) return {};

  try {
    // The exports: a CSV file, not JSON.
    if (response.ok && response.headers.get("content-type")?.includes("text/csv"))
      return { data: (await response.text()) as T };
    const body: unknown = await response.json();
    if (response.ok) return { data: body as T };
    const failure = readFailure(body);
    const fields = Predicate.isObject(body) ? body : {};
    const { type } = fields;
    // IdentityX names its problems in `type` ({API_URL}/problems/{slug}) and
    // sends no `code`.
    const slug = typeof type === "string" && type.includes("/")
      ? type.split("/").pop()
      : undefined;
    const errorId = slug || failure.code;
    const extra: IdentityProblem = {};
    for (const key of ["reason", "contact_email", "current_version", "document", "data_access_token"] as const) {
      if (typeof fields[key] === "string") extra[key] = fields[key];
    }
    if (typeof fields.data_access_expires_in === "number") extra.data_access_expires_in = fields.data_access_expires_in;
    if (Array.isArray(fields.documents)) extra.documents = fields.documents.filter(Predicate.isString);
    return {
      ...extra,
      ...(failure.message ? { message: failure.message } : {}),
      ...(errorId ? { error_id: errorId } : {}),
    };
  } catch {
    return { message: response.statusText };
  }
}

/**
 * In-flight refreshes, keyed by refresh token and shared across requests.
 *
 * The refresh token is single-use, so two concurrent requests arriving with the
 * same expired session must not both call `/auth/refresh`: the loser would be
 * logged out. Two requests that land in different isolates are separate
 * processes and still race — the next request then carries the winner's cookie.
 */
const refreshes = new Map<string, Promise<TokenResolution>>();

/**
 * The IdentityX server-managed session (BFF), with no framework imports. It owns
 * the IdentityX contract — endpoints, responses, refresh and the proxy guard —
 * and stays out of the storage and transport decisions, which the caller
 * injects.
 */
export function createIdentityXBff(config: IdentityXBffConfig) {
  const session = () => config.session();
  const readTimeoutMs = config.readTimeoutMs ?? DEFAULT_READ_TIMEOUT_MS;

  const identityXOrigin = new URL(config.identityX.baseURL).origin;
  const bindingFor = (url: string) =>
    new URL(url).origin === identityXOrigin ? config.bindings?.identityX : config.bindings?.api;

  const observedFetch = async (
    operation: string,
    url: string,
    init?: RequestInit,
    { timeout = false }: { timeout?: boolean } = {},
  ): Promise<Response> => {
    const started = performance.now();
    const method = (init?.method ?? "GET").toUpperCase();
    const path = new URL(url).pathname;
    // Carry the caller's trace across the boundary. Without this the span
    // stops at the BFF and the IdentityX/API calls that follow — refresh
    // included — are unattributable.
    const traceparent = config.request().headers.get("traceparent");
    try {
      const headers = new Headers(init?.headers);
      if (traceparent && !headers.has("traceparent")) {
        headers.set("traceparent", traceparent);
      }
      const binding = bindingFor(url);
      // Cloudflare sets CF-Connecting-IP on the request the user made.
      const clientIP = config.request().headers.get("CF-Connecting-IP");
      if (binding && clientIP) headers.set("X-Client-IP", clientIP);
      const userAgent = config.request().headers.get("User-Agent");
      if (userAgent && !headers.has("User-Agent")) {
        headers.set("User-Agent", userAgent);
      }

      const response = await (binding ? binding.fetch.bind(binding) : fetch)(url, {
        ...init,
        headers,
        ...(timeout && readTimeoutMs > 0 ? { signal: AbortSignal.timeout(readTimeoutMs) } : {}),
      });
      const failure = response.ok
        ? undefined
        : await readAnswer(response.clone());
      const event: IdentityXTransportLogEvent = {
        layer: "bff-server",
        operation,
        method,
        path,
        duration_ms: Math.round(performance.now() - started),
        success: response.ok,
        status: response.status,
        ...(traceparent ? { traceparent } : {}),
        ...(failure?.error_id ? { error_id: failure.error_id } : {}),
        ...(!response.ok ? { message: failure?.message ?? response.statusText } : {}),
      };
      if (config.observability?.logSuccesses || !response.ok) {
        (config.observability?.log ?? defaultBffLogger)(event);
      }
      return response;
    } catch (error) {
      const event: IdentityXTransportLogEvent = {
        layer: "bff-server",
        operation,
        method,
        path,
        duration_ms: Math.round(performance.now() - started),
        success: false,
        message: error instanceof Error ? error.message : "Network request failed",
        ...(traceparent ? { traceparent } : {}),
      };
      (config.observability?.log ?? defaultBffLogger)(event);
      throw error;
    }
  };

  const projectQuery = () => config.identityX.projectId
    ? `?project_id=${encodeURIComponent(config.identityX.projectId)}`
    : "";

  async function authenticate(
    path: string,
    init: RequestInit,
  ): Promise<ServerAuthResult> {
    const response = await observedFetch("authenticate", joinURL(config.identityX.baseURL, path), init);
    const answer = await readAnswer<AuthTokens>(response);
    const normalized = normalize(response, answer);
    if (!normalized.success || !answer.data) return normalized;

    const current = await session();
    await current.write(answer.data);
    return {
      success: true,
      code: response.status,
      has_password: answer.data.has_password,
      profile: getProfile(answer.data),
    };
  }

  async function refreshTokens(): Promise<TokenResolution> {
    const current = await session();
    const refreshToken = current.read()?.tokens?.refresh_token;
    if (!refreshToken) {
      return {
        success: false,
        sessionInvalid: true,
        error: {
          success: false,
          code: 401,
          error_id: "REFRESH_TOKEN_MISSING",
          message: "Session expired",
        },
      };
    }
    if (refreshToken.split(".").length !== 3) {
      await current.clear();
      return {
        success: false,
        sessionInvalid: true,
        error: {
          success: false,
          code: 401,
          error_id: "REFRESH_TOKEN_MALFORMED",
          message: "Session expired",
        },
      };
    }

    // An expired refresh token can only be refused, and asking would wake
    // IdentityX's container and database for nothing.
    const refreshExpiry = new Date(current.read()?.tokens?.refresh_expires_at ?? "").getTime();
    if (Number.isFinite(refreshExpiry) && refreshExpiry <= Date.now()) {
      await current.clear();
      return {
        success: false,
        sessionInvalid: true,
        error: {
          success: false,
          code: 401,
          error_id: "REFRESH_TOKEN_EXPIRED",
          message: "Session expired",
        },
      };
    }

    let refresh = refreshes.get(refreshToken);
    if (!refresh) {
      refresh = (async (): Promise<TokenResolution> => {
        let response: Response;
        try {
          response = await observedFetch(
            "refresh",
            joinURL(config.identityX.baseURL, "/auth/refresh"),
            {
              method: "POST",
              headers: { "Refresh-Token": refreshToken },
            },
          );
        } catch {
          return {
            success: false,
            sessionInvalid: false,
            error: {
              success: false,
              code: 503,
              error_id: "AUTH_SERVICE_UNAVAILABLE",
              message: "Authentication service unavailable",
            },
          };
        }

        const slug = response.ok ? undefined : await problemSlug(response.clone());
        const answer = await readAnswer<AuthTokens>(response);
        if (!response.ok || !answer.data?.access_token) {
          const normalized = normalize(response, answer);
          const sessionInvalid = response.status === 401 || response.status === 403;
          return {
            success: false,
            sessionInvalid,
            sessionDead: sessionInvalid && slug !== undefined && deadSessionProblems.has(slug),
            error: response.ok
              ? {
                success: false,
                code: 502,
                error_id: "INVALID_REFRESH_RESPONSE",
                message: "Authentication service returned invalid tokens",
              }
              : normalized,
          };
        }

        return { success: true, tokens: answer.data };
      })();
      refreshes.set(refreshToken, refresh);
      void refresh.finally(() => refreshes.delete(refreshToken));
    }

    const resolution = await refresh;
    if (resolution.success) await current.write(resolution.tokens);
    // A dead token ends the session: keeping the cookie would send it to
    // /auth/refresh again on every request until the cookie expires.
    else if (resolution.sessionDead) await current.clear();
    return resolution;
  }

  async function validTokens(): Promise<TokenResolution> {
    const current = await session();
    const tokens = current.read()?.tokens;
    if (!tokens) {
      return {
        success: false,
        sessionInvalid: true,
        error: {
          success: false,
          code: 401,
          error_id: "SESSION_MISSING",
          message: "Session expired",
        },
      };
    }

    const accessExpiry = new Date(tokens.access_expires_at).getTime();
    if (Number.isFinite(accessExpiry) && accessExpiry > Date.now() + 30_000) {
      return { success: true, tokens };
    }
    return refreshTokens();
  }

  async function fetchIdentity(
    operation: "introspect" | "introspectApiKey",
    headers: HeadersInit,
  ) {
    const response = await observedFetch(
      operation,
      joinURL(config.identityX.baseURL, "/auth/introspect"),
      { headers },
      { timeout: true },
    );
    return normalize(response, await readAnswer<BffIntrospectResponse>(response));
  }

  async function introspectApiKey(apiKey: string) {
    const result = await fetchIdentity("introspectApiKey", { "X-API-KEY": apiKey });
    const { projectId } = config.identityX;
    if (!result.success || !projectId) return result;

    // IdentityX identifies the key globally. Project-scoped apps must check ownership.
    if (result.data?.subject?.project_id === projectId) return result;

    return {
      success: false,
      code: 401,
      message: "Invalid API key for this project",
    };
  }

  return {
    async isSetupDone(): Promise<ServerAuthResult> {
      const response = await observedFetch(
        "isSetupDone",
        joinURL(config.identityX.baseURL, "/auth/setup"),
        undefined,
        { timeout: true },
      );
      return normalize(response, await readAnswer(response));
    },

    async introspect(
      apiKey?: string,
    ): Promise<ServerProxyResult<BffIntrospectResponse>> {
      if (apiKey) return introspectApiKey(apiKey);

      const resolution = await validTokens();
      if (!resolution.success) return resolution.error;

      return fetchIdentity("introspect", {
        Authorization: `Bearer ${resolution.tokens.access_token}`,
      });
    },

    async setup(email: string, password: string): Promise<ServerAuthResult> {
      return authenticate(`/auth/setup${projectQuery()}`, {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({ email, password }),
      });
    },

    async setPassword(
      password: string,
      documents?: Array<{
        document: string;
        version: string;
        accepted: boolean;
        language?: string;
      }>,
    ): Promise<ServerAuthResult> {
      const req = config.request();
      const origin = req.headers.get("Origin");
      if (origin && origin !== new URL(req.url).origin)
        return { success: false, code: 403, message: "Invalid request origin" };
      const resolution = await validTokens();
      if (!resolution.success) return resolution.error;
      return authenticate("/auth/set-password", {
        method: "POST",
        headers: {
          "Content-Type": "application/json",
          Authorization: "Bearer " + resolution.tokens.access_token,
        },
        body: JSON.stringify({
          password,
          ...(documents?.length ? { documents } : {}),
        }),
      });
    },

    async login(email: string, password: string): Promise<ServerAuthResult> {
      return authenticate(`/auth/login${projectQuery()}`, {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({ email, password }),
      });
    },

    async register(
      email: string,
      password: string,
      documents?: Array<{
        document: string;
        version: string;
        accepted: boolean;
        language?: string;
      }>,
    ): Promise<ServerAuthResult> {
      const response = await observedFetch(
        "register",
        joinURL(config.identityX.baseURL, `/auth/register${projectQuery()}`),
        {
          method: "POST",
          headers: { "Content-Type": "application/json" },
          body: JSON.stringify({
            email,
            password,
            ...(documents?.length ? { documents } : {}),
          }),
        },
      );
      return normalize(response, await readAnswer(response));
    },

    async loginWithProvider(
      provider: "github" | "google",
    ): Promise<ServerOperationResult<{ url: string }>> {
      const response = await observedFetch("loginWithProvider", joinURL(
        config.identityX.baseURL,
        `/auth/${provider}/connect${projectQuery()}`,
      ), undefined, { timeout: true });
      return normalize(response, await readAnswer<{ url: string }>(response));
    },

    async completeProviderLogin(
      provider: "github" | "google",
      code: string,
      state: string,
    ): Promise<ServerAuthResult> {
      const query = new URLSearchParams({ code, state });
      return authenticate(
        `/auth/${provider}/callback?${query}`,
        { method: "GET" },
      );
    },

    async logout(): Promise<ServerAuthResult> {
      const current = await session();
      const resolution = await validTokens();
      let result: ServerAuthResult = { success: true, code: 204 };

      if (resolution.success) {
        const response = await observedFetch("logout", joinURL(config.identityX.baseURL, "/auth/logout"), {
          method: "POST",
          // The access token ends the whole session, its refresh token included.
          headers: { Authorization: `Bearer ${resolution.tokens.access_token}` },
        });
        result = normalize(response, await readAnswer(response));
      }

      await current.clear();
      return result;
    },

    async refresh(): Promise<ServerAuthResult> {
      const resolution = await refreshTokens();
      return resolution.success
        ? {
          success: true,
          code: 200,
          has_password: resolution.tokens.has_password,
          profile: getProfile(resolution.tokens),
        }
        : resolution.error;
    },

    async restore(): Promise<ServerSessionSnapshot> {
      const current = await session();
      const tokens = current.read()?.tokens;
      const resolution = await validTokens();
      if (resolution.success) {
        const profile = getProfile(resolution.tokens);
        return { isAuthenticated: !!profile, profile };
      }
      if (!resolution.sessionInvalid) {
        const profile = getProfile(tokens, { allowExpired: true });
        return { isAuthenticated: !!profile, profile };
      }
      return {
        ...(resolution.error.code === 403 ? resolution.error : {}),
        isAuthenticated: false, profile: null,
      };
    },

    async request<T extends SerializableValue = SerializableValue>(
      input: ServerProxyRequest,
    ): Promise<ServerProxyResult<T>> {
      if (!input.path.startsWith("/") || input.path.startsWith("//")) {
        return { success: false, code: 400, message: "Invalid service path" };
      }

      if (config.allowProxyRequest && !config.allowProxyRequest(input)) {
        return { success: false, code: 403, message: "Unsupported service request" };
      }

      const request = config.request();
      const method = (input.method ?? "GET").toUpperCase();
      if (!["GET", "HEAD", "OPTIONS"].includes(method)) {
        const origin = request.headers.get("Origin");
        if (origin && origin !== new URL(request.url).origin) {
          return { success: false, code: 403, message: "Invalid request origin" };
        }
      }

      const restricted = input.dataAccessToken;
      if (restricted && !(input.target === "identityx" &&
        ((method === "GET" && input.path === "/me/export") ||
          (method === "POST" && input.path === "/auth/deactivate")))) {
        return { success: false, code: 403, message: "Invalid data access operation" };
      }
      const anonymousAuthRequest =
        input.target === "identityx" &&
        method === "POST" &&
        [
          "/auth/verify-email",
          "/auth/resend-verification",
          "/auth/forgot-password",
          "/auth/reset-password",
          "/auth/change-email:confirm",
        ].includes(input.path);
      const publicDocument = input.target === "identityx" && method === "GET" &&
        /^\/(?:projects\/[^/]+\/)?legal-documents\/(?:terms|privacy_policy|project_agreement)$/.test(input.path);
      const resolution = restricted || anonymousAuthRequest || publicDocument ? undefined : await validTokens();
      if (
        resolution &&
        !resolution.success &&
        (method !== "GET" || !resolution.sessionInvalid || resolution.error.code === 403)
      ) {
        return resolution.error;
      }

      const headers = restricted ? new Headers({ Authorization: `Bearer ${restricted}` }) : new Headers(input.headers);
      if (resolution?.success) {
        headers.set("Authorization", `Bearer ${resolution.tokens.access_token}`);
      }
      if (input.body !== undefined && !headers.has("Content-Type")) {
        headers.set("Content-Type", "application/json");
      }

      const targetBaseURL = input.target === "identityx"
        ? config.identityX.baseURL
        : config.apiBaseURL;
      const operation = input.target === "identityx"
        ? "identityXRequest"
        : "apiRequest";
      let hasPassword = resolution?.success ? resolution.tokens.has_password : undefined;
      const safe = isSafeMethod(method);
      const send = () =>
        observedFetch(
          operation,
          joinURL(targetBaseURL, input.path),
          {
            method,
            headers,
            body: input.body === undefined ? undefined : JSON.stringify(input.body),
          },
          { timeout: safe },
        );

      try {
        let response = await send();
        if (response.status === 401 && resolution?.success) {
          const refreshed = await refreshTokens();
          if (!refreshed.success) return refreshed.error;
          hasPassword = refreshed.tokens.has_password;
          headers.set("Authorization", `Bearer ${refreshed.tokens.access_token}`);
          response = await send();
        }
        const result = normalize(response, await readAnswer<T>(response));
        if (
          !restricted && result.success &&
          targetBaseURL === config.identityX.baseURL &&
          method === "POST" &&
          ["/auth/change-password", "/auth/deactivate", "/auth/logout-all"].includes(input.path)
        ) {
          // These operations revoke the caller's session at IdentityX.
          await (await session()).clear();
        }
        if (hasPassword === false) return { ...result, has_password: false };
        return result;
      } catch (error) {
        // A read that could not be completed is reported as an upstream
        // failure the client knows how to show, rather than a server error.
        // Writes still throw: whether they landed is not ours to guess.
        if (!safe) throw error;
        return isTimeout(error)
          ? { success: false, code: 504, error_id: "UPSTREAM_TIMEOUT", message: "Upstream service timed out" }
          : {
            success: false,
            code: 503,
            error_id: "UPSTREAM_UNAVAILABLE",
            message: "Upstream service unavailable",
          };
      }
    },
  };
}

export type IdentityXBff = ReturnType<typeof createIdentityXBff>;
export type {
  IdentityXOAuthProvider,
  ProxyHttpMethod,
  ServerAuthResult,
  ServerOperationResult,
  ServerProxyRequest,
  ServerProxyResult,
  ServerSessionSnapshot,
} from "./types";
