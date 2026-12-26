import * as Predicate from "effect/Predicate";
import { itemsOf } from "@trieoh/api-client/wire";
import {
  createDefaultFetchClient,
  type DefaultFetchResult,
} from "@trieoh/envoy-fetch-ts";
import {
  type ApiResponse,
  type AuthCallbacks,
  type AuthService,
  type AuthTokens,
  type OAuthProviderDiscoveryItem,
  type TokenSubject,
} from "@trieoh/identityx-sdk-ts";
import {
  addActiveSpanEvent,
  getTraceparent,
  setActiveSpanAttributes,
  withSpan,
} from "../../tracing/spans";
import { BFF_PATH } from "./constants";
import type {
  IdentityProblem,
  BffIntrospectResponse,
  IdentityXTransportLogEvent,
  ProxyHttpMethod,
  SerializableValue,
  ServerAuthResult,
  ServerProxyRequest,
  ServerProxyResult,
  ServerSessionSnapshot,
} from "./types";

/**
 * How an adapter reaches the BFF. `call` is the whole contract: one operation
 * name plus its input. Every transport — TanStack Start server functions, an
 * HTTP endpoint, a stub in a test — plugs in here.
 */
export interface BffTransport {
  call<T>(op: string, input?: unknown): Promise<T>;
  /** Operations this transport implements. Omitted = all of them. */
  has?(op: string): boolean;
}

/** Same-origin transport for the Worker BFF. The browser sends the cookie itself. */
export const httpBffTransport: BffTransport = {
  async call<T>(op: string, input?: unknown): Promise<T> {
    const traceparent = getTraceparent();
    const response = await fetch(BFF_PATH, {
      method: "POST",
      credentials: "same-origin",
      headers: {
        "Content-Type": "application/json",
        ...(traceparent ? { traceparent } : {}),
      },
      body: JSON.stringify({ op, input }),
    });
    const result = (await response.json()) as T & {
      code?: number;
      error_id?: string;
      has_password?: boolean;
    };
    return observeIdentityResult(result);
  },
};

export interface BffClientOptions {
  projectId?: string;
  routeAccountRequests?: boolean;
  log?: (event: IdentityXTransportLogEvent) => void;
  logSuccesses?: boolean;
}

/**
 * Structural twin of the framework adapters (`AuthProviderAdapter` in both the
 * React and Solid SDKs), so one implementation serves either provider.
 */
export interface BffAuthAdapter {
  createAuth(context: {
    callbacks: AuthCallbacks;
    defaultAuth: AuthService;
    getProfile(): TokenSubject | null;
    setProfile(profile: TokenSubject | null): void;
    setAuthenticated(authenticated: boolean): void;
  }): AuthService;
  restoreSession(): Promise<boolean | ServerSessionSnapshot>;
}

function isSerializable(value: unknown): value is SerializableValue {
  if (value === null || Predicate.isString(value) || Predicate.isNumber(value) || Predicate.isBoolean(value)) return true;
  if (Array.isArray(value)) return value.every(isSerializable);
  return Predicate.isObject(value) && Object.values(value).every(isSerializable);
}

const traceOperation = <T>(name: string, call: () => Promise<T>) =>
  withSpan(`bff:${name}`, call);

function authResponse<T>(result: ServerAuthResult): ApiResponse<T> {
  const base = {
    module: "identityx-bff",
    message: result.message ?? (result.success ? "OK" : "Authentication failed"),
    timestamp: new Date().toISOString(),
    code: result.code,
  };
  if (result.success) {
    return {
      ...base,
      success: true,
      data: (result.has_password === undefined ? undefined : { has_password: result.has_password }) as T,
    };
  }
  return {
    ...result,
    ...base,
    success: false,
    error_id: result.error_id ?? "IDENTITYX_BFF_ERROR",
    ...(result.trace ? { trace: result.trace } : {}),
  };
}

export function proxyResultToApiResponse<T>(result: ServerProxyResult): ApiResponse<T> {
  const base = {
    module: "identityx-bff",
    message: result.message ?? (result.success ? "OK" : "Request failed"),
    timestamp: new Date().toISOString(),
    code: result.code,
  };
  return result.success
    ? { ...base, success: true, data: result.data as T }
    : {
      ...result,
      ...base,
      success: false,
      error_id: result.error_id ?? "IDENTITYX_BFF_ERROR",
      ...(result.trace ? { trace: result.trace } : {}),
    };
}

function defaultTransportLogger(event: IdentityXTransportLogEvent): void {
  const method = event.success ? "info" : "error";
  console[method]("[identityx-transport]", event);
}

/**
 * Framework-neutral IdentityX auth adapter over a {@link BffTransport}: it owns
 * the mapping between BFF results and the SDK's `AuthService`, and the local
 * profile/authenticated state, so no app has to re-declare it.
 */
export function createBffAuthAdapter(
  transport: BffTransport,
  options: BffClientOptions = {},
): BffAuthAdapter {
  const supports = (op: string) => transport.has?.(op) ?? true;

  return {
    restoreSession: () =>
      traceOperation("restoreSession", () => transport.call<ServerSessionSnapshot>("restore")),

    createAuth({
      callbacks,
      defaultAuth,
      getProfile,
      setProfile,
      setAuthenticated,
    }): AuthService {
      const proxyResponse = async <T>(
        operation: string,
        path: string,
        method: ProxyHttpMethod = "GET",
        body?: SerializableValue,
      ): Promise<ApiResponse<T>> => {
        const started = performance.now();
        const result = await withSpan(`bff:${operation}`, async () => {
          setActiveSpanAttributes({
            "bff.operation": operation,
            "bff.target": "identityx",
            "bff.path": path.split("?", 1)[0] ?? path,
            "bff.method": method,
          });
          addActiveSpanEvent("bff.request.started");
          const traceparent = getTraceparent();
          const response = await transport.call<ServerProxyResult>("request", {
            path,
            target: "identityx",
            method,
            ...(body === undefined ? {} : { body }),
            ...(traceparent ? { headers: { traceparent } } : {}),
          });
          setActiveSpanAttributes({
            "bff.success": response.success,
            "bff.status": response.code,
            ...(response.error_id ? { "bff.error_id": response.error_id } : {}),
          });
          addActiveSpanEvent(
            response.success ? "bff.request.completed" : "bff.request.failed",
          );
          return response;
        });
        const event: IdentityXTransportLogEvent = {
          layer: "bff-client",
          operation,
          method,
          path,
          duration_ms: Math.round(performance.now() - started),
          success: result.success,
          status: result.code,
          ...(result.error_id ? { error_id: result.error_id } : {}),
          ...(result.message ? { message: result.message } : {}),
        };
        if (options.logSuccesses || !result.success) {
          (options.log ?? defaultTransportLogger)(event);
        }
        return proxyResultToApiResponse<T>(result);
      };

      const projectPath = (suffix: string, overrideProjectId?: string) => {
        const projectId = overrideProjectId ?? options.projectId;
        return projectId ? `/projects/${projectId}${suffix}` : suffix;
      };

      return {
        ...defaultAuth,
        isSetupDone: supports("isSetupDone")
          ? async () => authResponse<void>(await transport.call<ServerAuthResult>("isSetupDone"))
          : defaultAuth.isSetupDone,
        setup: supports("setup")
          ? async (email, password) => {
            const result = await traceOperation("setup", () =>
              transport.call<ServerAuthResult>("setup", { email, password }));
            const response = authResponse<AuthTokens>(result);
            if (result.success) {
              setProfile(result.profile ?? null);
              setAuthenticated(true);
              callbacks.onSetup?.(response);
            }
            return response;
          }
          : defaultAuth.setup,
        profile: getProfile,
        setPassword: async (
          password: string,
          documents?: Array<{
            document: string;
            version: string;
            accepted: boolean;
            language?: string;
          }>,
        ) => {
          const result = await transport.call<ServerAuthResult>("setPassword", {
            password,
            ...(documents?.length ? { documents } : {}),
          });
          if (result.success) {
            setProfile(result.profile ?? null);
            setAuthenticated(true);
          }
          return authResponse<AuthTokens>(result);
        },
        confirmEmailChange: (token: string) => proxyResponse<void>("confirmEmailChange", "/auth/change-email:confirm", "POST", { token }),
        login: async (email, password) => {
          const result = await traceOperation("login", () =>
            transport.call<ServerAuthResult>("login", { email, password }));
          const response = authResponse<AuthTokens>(result);
          if (result.success) {
            setProfile(result.profile ?? null);
            setAuthenticated(true);
            callbacks.onLogin?.(response);
          }
          return response;
        },
        register: supports("register")
          ? async (
            email,
            password,
            documents?: Array<{
              document: string;
              version: string;
              accepted: boolean;
              language?: string;
            }>,
          ) => {
            const result = await traceOperation("register", () =>
              transport.call<ServerAuthResult>("register", {
                email,
                password,
                ...(documents?.length ? { documents } : {}),
              }),
            );
            const response = authResponse<void>(result);
            if (result.success) callbacks.onRegister?.(response);
            return response;
          }
          : defaultAuth.register,
        loginWithProvider: supports("loginWithProvider")
          ? async (provider) => {
            const result = await traceOperation("loginWithProvider", () =>
              transport.call<ServerAuthResult & { data?: { url: string } }>(
                "loginWithProvider",
                { provider },
              ));
            const base = authResponse<{ url: string }>(result);
            return result.success
              ? { ...base, success: true, data: result.data! }
              : base;
          }
          : defaultAuth.loginWithProvider,
        completeProviderLogin: supports("completeProviderLogin")
          ? async (provider, code, state) => {
            const result = await traceOperation("completeProviderLogin", () =>
              transport.call<ServerAuthResult>("completeProviderLogin", {
                provider,
                code,
                state,
              }));
            const response = authResponse<AuthTokens>(result);
            if (result.success) {
              setProfile(result.profile ?? null);
              setAuthenticated(true);
              callbacks.onLogin?.(response);
            }
            return response;
          }
          : defaultAuth.completeProviderLogin,
        logout: async () => {
          const result = await traceOperation("logout", () =>
            transport.call<ServerAuthResult>("logout"));
          const response = authResponse<void>(result);
          setProfile(null);
          setAuthenticated(false);
          return response;
        },
        refresh: async () => {
          const result = await traceOperation("refresh", () =>
            transport.call<ServerAuthResult>("refresh"));
          const response = authResponse<AuthTokens>(result);
          if (result.success) {
            setProfile(result.profile ?? getProfile());
            setAuthenticated(true);
            callbacks.onRefresh?.(response);
          } else if (result.code === 401 || result.code === 403) {
            setProfile(null);
            setAuthenticated(false);
          }
          return response;
        },
        introspect: supports("introspect")
          ? async (apiKey?: string) => {
            const result = await traceOperation("introspect", () =>
              transport.call<ServerProxyResult<BffIntrospectResponse>>(
                "introspect",
                apiKey ? { apiKey } : undefined,
              ));
            const base = {
              module: "identityx-bff",
              message: result.message ?? (result.success ? "OK" : "Introspect failed"),
              timestamp: new Date().toISOString(),
              code: result.code,
            };
            if (result.success) {
              const profile = getProfile();
              if (!apiKey && profile && result.data?.has_password !== undefined)
                setProfile({ ...profile, has_password: result.data.has_password });
              return { ...base, success: true, data: result.data! };
            }
            return {
              ...base,
              success: false,
              error_id: result.error_id ?? "INTROSPECT_ERROR",
              ...(result.trace ? { trace: result.trace } : {}),
            };
          }
          : defaultAuth.introspect,
        ...(supports("request") ? {
          sendForgotPassword: (email: string) =>
            proxyResponse<void>("sendForgotPassword", "/auth/forgot-password", "POST", {
              email,
              ...(options.projectId ? { project_id: options.projectId } : {}),
            }),
          resetPassword: (token: string, password: string, options?: { revokeApiKeys?: boolean }) =>
            proxyResponse<void>("resetPassword", "/auth/reset-password", "POST", {
              token, password, ...(options?.revokeApiKeys ? { revoke_api_keys: true } : {}),
            }),
          verifyEmail: async (token: string) => {
            const response = await proxyResponse<void>(
              "verifyEmail",
              "/auth/verify-email",
              "POST",
              { token },
            );
            return response.success
              ? response
              : {
                ...response,
                message:
                  "Este link de verificação expirou ou não é válido. Solicite um novo link para confirmar seu e-mail.",
              };
          },
          resendVerifyEmail: (email: string) =>
            proxyResponse<void>("resendVerifyEmail", "/auth/resend-verification", "POST", {
              email,
              ...(options.projectId ? { project_id: options.projectId } : {}),
            }),
          getProjectProfile: (actorId: string, projectId?: string) =>
            proxyResponse("getProjectProfile", projectPath(`/actors/${actorId}/profile`, projectId)),
          upsertProjectProfile: (actorId: string, data: { profile: Record<string, unknown> }, projectId?: string) =>
            proxyResponse("upsertProjectProfile", projectPath(`/actors/${actorId}/profile`, projectId), "PUT", data as SerializableValue),
          getPlatformProfile: (actorId: string) =>
            proxyResponse("getPlatformProfile", `/actors/${actorId}/profile`),
          upsertPlatformProfile: (actorId: string, data: { profile: Record<string, unknown> }) =>
            proxyResponse("upsertPlatformProfile", `/actors/${actorId}/profile`, "PUT", data as SerializableValue),
          getProfileSchema: (projectId?: string) =>
            proxyResponse("getProfileSchema", projectPath("/profile-schema", projectId)),
          upsertProfileSchema: (data: { schema: Record<string, unknown>; active: boolean }, projectId?: string) =>
            proxyResponse("upsertProfileSchema", projectPath("/profile-schema", projectId), "PUT", data as SerializableValue),
          getActorProfile: (actorId: string, projectId?: string) =>
            proxyResponse("getActorProfile", projectPath(`/actors/${actorId}/profile`, projectId)),
          upsertActorProfile: (actorId: string, data: { profile: Record<string, unknown> }, projectId?: string) =>
            proxyResponse("upsertActorProfile", projectPath(`/actors/${actorId}/profile`, projectId), "PUT", data as SerializableValue),
          // These three look public in the SDK, but in BFF mode a
          // direct call would leave the browser for IdentityX with no
          // session (and usually fail CORS), so they go through the
          // proxy like everything else.
          getProfileByHandle: (handle: string) =>
            proxyResponse("getProfileByHandle", `/profiles/by-handle/${encodeURIComponent(handle)}`),
          getOAuthProviders: async (overrideProjectId?: string) => {
            const projectId = overrideProjectId ?? options.projectId;
            const query = projectId
              ? `?project_id=${encodeURIComponent(projectId)}`
              : "";
            const res = await proxyResponse<unknown>("getOAuthProviders", `/auth/oauth-providers${query}`);
            // Callers get the array; IdentityX sends it as { items }.
            return res.success
              ? { ...res, data: itemsOf<OAuthProviderDiscoveryItem>(res.data) }
              : res;
          },
          health: () => proxyResponse("health", "/health"),
        } : {}),
      };
    },
  };
}

/**
 * API transport for a BFF-backed app: every request is proxied through the
 * session, so the browser never holds a token.
 */
export function createBffProxyFetchers(
  transport: BffTransport,
  options: BffClientOptions = {},
  onSessionInvalid: () => void = () => undefined,
) {
  const adapter = async (url: string, init?: RequestInit): Promise<Response> => {
    const started = performance.now();
    const headers = Object.fromEntries(new Headers(init?.headers).entries());
    let body: SerializableValue | undefined;
    if (typeof init?.body === "string" && init.body.length > 0) {
      try {
        const parsed: unknown = JSON.parse(init.body);
        if (!isSerializable(parsed)) throw new Error("Request body is not JSON serializable");
        body = parsed;
      } catch {
        body = init.body;
      }
    }

    const method = (init?.method ?? "GET").toUpperCase();
    if (!["GET", "POST", "PUT", "PATCH", "DELETE"].includes(method)) {
      throw new Error(`Unsupported proxy method: ${method}`);
    }

    const path = url.split("?", 1)[0] ?? url;
    const accountRequest = options.routeAccountRequests && isAccountPath(path);
    const normalizedPath = path.replace(
      /[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}/gi,
      "{id}",
    );

    const result = await withSpan(`bff: ${method} ${normalizedPath}`, async () => {
      setActiveSpanAttributes({
        "bff.operation": "apiRequest",
        "bff.target": accountRequest ? "identityx" : "api",
        "bff.path": path,
        "bff.method": method,
      });
      addActiveSpanEvent("bff.request.started");
      const traceparent = getTraceparent();
      if (traceparent) headers["traceparent"] = traceparent;
      const response = await transport.call<ServerProxyResult>("request", {
        ...(accountRequest ? { target: "identityx" as const } : {}),
        path: url,
        method: method as ProxyHttpMethod,
        ...(body === undefined ? {} : { body }),
        ...(Object.keys(headers).length === 0 ? {} : { headers }),
      } satisfies ServerProxyRequest);
      setActiveSpanAttributes({
        "bff.success": response.success,
        "bff.status": response.code,
        ...(response.error_id ? { "bff.error_id": response.error_id } : {}),
      });
      addActiveSpanEvent(
        response.success ? "bff.request.completed" : "bff.request.failed",
      );
      return response;
    });
    if (result.code === 401) onSessionInvalid();
    const event: IdentityXTransportLogEvent = {
      layer: "bff-client",
      operation: "apiRequest",
      method,
      path: url.split("?", 1)[0] ?? url,
      duration_ms: Math.round(performance.now() - started),
      success: result.success,
      status: result.code,
      ...(result.error_id ? { error_id: result.error_id } : {}),
      ...(result.message ? { message: result.message } : {}),
    };
    if (options.logSuccesses || !result.success) {
      (options.log ?? defaultTransportLogger)(event);
    }
    const payload = {
      ...result,
      module: "server-proxy",
      message: result.message ?? (result.success ? "OK" : "Request failed"),
      timestamp: new Date().toISOString(),
      code: result.code,
      ...(result.data === undefined ? {} : { data: result.data }),
      ...(result.success
        ? {}
        : { error_id: result.error_id ?? "SERVER_PROXY_ERROR" }),
      ...(result.trace ? { trace: result.trace } : {}),
    };
    // Response.json cannot construct a response with a body for null-body
    // statuses such as 204. The proxy transport still needs a JSON envelope
    // for the fetch client, so use 200 while preserving the upstream code in
    // the payload.
    const transportStatus = [204, 205, 304].includes(result.code)
      ? 200
      : result.code;
    return Response.json(payload, { status: transportStatus });
  };

  const client = createDefaultFetchClient({ adapter });
  return {
    authFetcher: client,
    authQueryFetcher: async <T>(path: string): Promise<T> => {
      const result: DefaultFetchResult<T> = await client.get<T>(path);
      if (!result.success) throw result;
      return result.data;
    },
  };
}

export type {
  ServerAuthResult,
  ServerProxyRequest,
  ServerProxyResult,
  ServerSessionSnapshot,
} from "./types";

export type { IdentityProblem } from "./types";

function isAccountPath(path: string) {
  return /^\/(?:me\/(?:legal-documents|export)|auth\/deactivate|(?:projects\/[^/]+\/)?legal-documents\/[^/]+(?:\/acceptances)?)$/.test(path);
}

// Restore can finish before the UI mounts. Keep restricted credentials only in memory.
let blocked: IdentityProblem | undefined;
const listeners = new Set<() => void>();
export const currentBlock = () => blocked;
export function subscribeBlock(fn: () => void) {
  listeners.add(fn);
  return () => { listeners.delete(fn); };
}
export function clearBlock() {
  blocked = undefined;
  listeners.forEach(fn => fn());
}
export function observeIdentityResult<T>(result: T): T {
  if (typeof window === "undefined" || !result) return result;
  const problem = result as IdentityProblem & { has_password?: boolean };
  if (problem.has_password === false || problem.error_id === "password-setup-required") {
    window.dispatchEvent(new Event("identityx:password-required"));
  }
  if (problem.error_id === "legal-acceptance-overdue") {
    window.dispatchEvent(new Event("identityx:legal-overdue"));
  }
  if (["account-banned", "project-banned", "project-agreement-overdue", "sign-ups-closed"].includes(problem.error_id ?? "")) {
    blocked = problem;
    listeners.forEach(fn => fn());
  }
  return result;
}

const blockTexts = {
  "account-banned": {
    pt: { title: "Conta banida", description: "Você não pode mais usar esta conta." },
    en: { title: "Account banned", description: "You can no longer use this account." },
  },
  "project-banned": {
    pt: { title: "Projeto suspenso", description: "Ninguém consegue entrar enquanto ele estiver suspenso." },
    en: { title: "Project suspended", description: "Nobody can sign in while it is suspended." },
  },
  "project-agreement-overdue": {
    pt: { title: "Projeto fechado", description: "O acesso volta assim que o proprietário aceitar o acordo do projeto." },
    en: { title: "Project closed", description: "You can sign in again once the owner accepts the project agreement." },
  },
  "sign-ups-closed": {
    pt: { title: "Cadastros encerrados", description: "Se você já tem uma conta, ainda pode entrar." },
    en: { title: "Sign-ups closed", description: "If you already have an account, you can still sign in." },
  },
};
/** Why the account or its project can't be used, in words for the person. */
export const blockText = (problem: IdentityProblem, locale: "pt" | "en") =>
  (blockTexts[problem.error_id as keyof typeof blockTexts] ?? blockTexts["sign-ups-closed"])[locale];

export type AccountRequest = (input: ServerProxyRequest) => Promise<ServerProxyResult>;
/** IdentityX needs the exact name of every personal project before it closes the account that owns them. */
export const needsProjectNames = (error: unknown) =>
  (error as IdentityProblem | undefined)?.error_id === "project-names-confirmation-mismatch";

export async function accountAction(
  request: AccountRequest,
  close: boolean,
  dataAccessToken?: string,
  projectNames: string[] = [],
) {
  const result = await request({
    target: "identityx",
    ...(dataAccessToken ? { dataAccessToken } : {}),
    ...(close ? { path: "/auth/deactivate", method: "POST", body: projectNames.length ? { confirm_project_names: projectNames } : {} } : { path: "/me/export", method: "GET" }),
  });
  if (!result.success)
    throw Object.assign(new Error(result.message || "Account request failed"), { error_id: result.error_id });
  if (close) return;
  const link = document.createElement("a");
  link.href = URL.createObjectURL(new Blob([JSON.stringify(result.data, null, 2)], { type: "application/json" }));
  link.download = "my-data-export.json";
  link.click();
  setTimeout(() => URL.revokeObjectURL(link.href), 1000);
}

// IdentityX also issues deadlines when enforcement is off. Only the response
// from /me/legal-documents decides whether the account is blocked.
export function watchLegalDeadlines(
  tokenDue: string | undefined,
  items: readonly { needs_acceptance: boolean; deadline?: string | null }[],
  reload: () => void,
) {
  const now = Date.now();
  const deadlines = [
    tokenDue,
    ...items.filter((item) => item.needs_acceptance).map((item) => item.deadline),
  ]
    .map((value) => Date.parse(value ?? ""))
    .filter((time) => time > now)
    .sort((a, b) => a - b);

  // The initial status request covers elapsed deadlines. Recheck future
  // ones even when an older deadline stays in the token after acceptance.
  let timer: ReturnType<typeof setTimeout>;
  function schedule() {
    const next = deadlines[0];
    if (next === undefined) return;
    timer = setTimeout(() => {
      const current = Date.now();
      if (current >= next) {
        while ((deadlines[0] ?? Infinity) <= current) deadlines.shift();
        reload();
      }
      schedule();
    }, Math.min(2_147_483_647, Math.max(0, next - Date.now())));
  }
  schedule();
  return () => clearTimeout(timer);
}
