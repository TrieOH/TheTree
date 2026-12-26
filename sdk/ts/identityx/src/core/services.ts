import { clearAuthTokens, getStoredRefreshToken, getUserInfo, saveAuthSession } from "../utils/token-utils";
import { validateProjectKey } from "../utils/env-validator";
import type { Api, ApiResponse } from "./api";
import { env } from "./env";
import { itemsOf, toFailure } from "./wire";
import type { IntrospectResponse } from "../types/instropect-types";
import type { AuthTokens } from "../types/token-types";
import type { OAuthProviderI } from "../types/common-types";
import type { ActorProfile, OAuthProviderDiscoveryItem, ProfileSchema, UpsertProfileRequest, UpsertProfileSchemaRequest } from "../types/auth-types";

export interface AuthCallbacks {
  onLogin?: (res: ApiResponse<AuthTokens>) => void;
  onSetup?: (res: ApiResponse<AuthTokens>) => void;
  onRegister?: (res: ApiResponse<void>) => void;
  onVerify?: (res: ApiResponse<void>) => void;
  onResetPassword?: (res: ApiResponse<void>) => void;
  onRefresh?: (res?: ApiResponse<AuthTokens>) => void;
}

/** Session of the api instance this service was built for. */
const tokensOf = (apiInstance: Api) => apiInstance.interceptor.tokenStore;

export const createAuthService = (apiInstance: Api, callbacks?: AuthCallbacks) => ({
  isSetupDone: async () => apiInstance.get<void>("/auth/setup", { requiresAuth: false }),

  setup: async (email: string, password: string) => {
    if (env.PROJECT_ID) validateProjectKey();
    const url = `/auth/setup${env.PROJECT_ID ? `?project_id=${env.PROJECT_ID}` : ""}`;
    const res = await apiInstance.post<AuthTokens>(
      url,
      { email, password },
      { requiresAuth: false }
    );

    if (res.success) {
      saveAuthSession(res.data, tokensOf(apiInstance));
      callbacks?.onSetup?.(res);
    }

    return res;
  },

  login: async (email: string, password: string) => {
    if (env.PROJECT_ID) validateProjectKey();
    const url = `/auth/login${env.PROJECT_ID ? `?project_id=${env.PROJECT_ID}` : ""}`;
    const res = await apiInstance.post<AuthTokens>(
      url,
      { email, password },
      { requiresAuth: false }
    );

    if (res.success) {
      saveAuthSession(res.data, tokensOf(apiInstance));
      callbacks?.onLogin?.(res);
    }

    return res;
  },

  loginWithProvider: async (provider: OAuthProviderI) => {
    if (env.PROJECT_ID) validateProjectKey();
    const query = env.PROJECT_ID
      ? `?${new URLSearchParams({ project_id: env.PROJECT_ID })}`
      : "";
    const url = `/auth/${provider}/connect${query}`;
    const res = await apiInstance.get<{ url: string }>(url, { requiresAuth: false });
    return res;
  },

  completeProviderLogin: async (provider: OAuthProviderI, code: string, state: string) => {
    const query = new URLSearchParams({ code, state });
    const url = `/auth/${provider}/callback?${query}`;
    const res = await apiInstance.get<AuthTokens>(url, { requiresAuth: false });
    if (res.success) {
      saveAuthSession(res.data, tokensOf(apiInstance));
      callbacks?.onLogin?.(res);
    }
    return res;
  },

  register: async (
    email: string,
    password: string,
    documents?: Array<{
      document: string;
      version: string;
      accepted: boolean;
      language?: string;
    }>,
  ) => {
    const options = { requiresAuth: false };
    const url = `/auth/register${env.PROJECT_ID ? `?project_id=${env.PROJECT_ID}` : ""}`;
    if (env.PROJECT_ID) validateProjectKey();

    const res = await apiInstance.post<void>(
      url,
      { email, password, ...(documents?.length ? { documents } : {}) },
      options,
    );
    if (res.success) callbacks?.onRegister?.(res);
    return res;
  },

  logout: async (options?: { forceLogout?: boolean }) => {
    const url = `/auth/logout${env.PROJECT_ID ? `?project_id=${env.PROJECT_ID}` : ""}`;
    // The access token ends the whole session, its refresh token included.
    const res = await apiInstance.post<void>(url);
    if (res.success || options?.forceLogout) clearAuthTokens(tokensOf(apiInstance));
    return res;
  },

  refresh: async () => {
    // `/auth/refresh` takes the token in a header, never in the body, and the
    // interceptor only adds `Authorization` — without this the call is rejected.
    const res = await apiInstance.post<AuthTokens>(
      "/auth/refresh",
      undefined,
      {
        skipRefresh: true,
        headers: { "Refresh-Token": getStoredRefreshToken(tokensOf(apiInstance)) ?? "" },
      }
    );

    if (res.success) {
      saveAuthSession(res.data, tokensOf(apiInstance));
      callbacks?.onRefresh?.(res);
    }

    return res;
  },

  profile: () => getUserInfo(tokensOf(apiInstance)),

  sendForgotPassword: async (email: string) => {
    const options = { requiresAuth: false };
    if (env.PROJECT_ID) validateProjectKey();
    return apiInstance.post<void>(
      "/auth/forgot-password",
      { email, ...(env.PROJECT_ID ? { project_id: env.PROJECT_ID } : {}) },
      options,
    );
  },

  setPassword: async (
    password: string,
    documents?: Array<{
      document: string;
      version: string;
      accepted: boolean;
      language?: string;
    }>,
  ) => {
    const result = await apiInstance.post<AuthTokens>("/auth/set-password", {
      password,
      ...(documents?.length ? { documents } : {}),
    });
    if (result.success) saveAuthSession(result.data, tokensOf(apiInstance));
    return result;
  },

  confirmEmailChange: (token: string) =>
    apiInstance.post<void>("/auth/change-email:confirm", { token }, { requiresAuth: false }),

  /** With `revokeApiKeys`, the user's API keys stop working too. */
  resetPassword: async (token: string, password: string, options?: { revokeApiKeys?: boolean }) => {
    const res = await apiInstance.post<void>(
      "/auth/reset-password",
      { token, password, ...(options?.revokeApiKeys ? { revoke_api_keys: true } : {}) },
      { requiresAuth: false },
    );
    if (res.success) callbacks?.onResetPassword?.(res);
    return res;
  },

  verifyEmail: async (token: string) => {
    const res = await apiInstance.post<void>(
      "/auth/verify-email",
      { token },
      { requiresAuth: false },
    );
    if (res.success) callbacks?.onVerify?.(res);
    return res;
  },

  resendVerifyEmail: async (email: string) => {
    if (env.PROJECT_ID) validateProjectKey();
    return apiInstance.post<void>(
      "/auth/resend-verification",
      { email, ...(env.PROJECT_ID ? { project_id: env.PROJECT_ID } : {}) },
      { requiresAuth: false },
    );
  },

  /** Who a session or an API key belongs to. A key of another project is refused. */
  introspect: async (apiKey?: string) => {
    const response = await apiInstance.get<IntrospectResponse>("/auth/introspect", {
      requiresAuth: !apiKey,
      headers: apiKey ? { "X-API-KEY": apiKey } : undefined,
    });
    // IdentityX says who any valid key belongs to, so the project is ours to check.
    if (apiKey && env.PROJECT_ID && response.success && response.data.subject.project_id !== env.PROJECT_ID)
      return { ...toFailure({ detail: "the API key isn't one of this project" }, 401), success: false as const };
    if (!apiKey && response.success && response.data.has_password === false && typeof window !== "undefined")
      window.dispatchEvent(new Event("identityx:password-required"));
    return response;
  },

  getOAuthProviders: async (overrideProjectId?: string) => {
    const projectId = overrideProjectId ?? env.PROJECT_ID;
    if (projectId) validateProjectKey();

    const query = projectId ? `?project_id=${projectId}` : "";
    const url = `/auth/oauth-providers${query}`;

    const res = await apiInstance.get<unknown>(url, { requiresAuth: false });
    // Callers get the array; IdentityX sends it as { items }.
    return res.success
      ? { ...res, data: itemsOf<OAuthProviderDiscoveryItem>(res.data) }
      : res;
  },

  getProjectProfile: async (actorId: string, overrideProjectId?: string) => {
    const projectId = overrideProjectId ?? env.PROJECT_ID;
    if (projectId) validateProjectKey();

    const url = `/projects/${projectId}/actors/${actorId}/profile`;
    return apiInstance.get<ActorProfile>(url);
  },

  getPlatformProfile: async (actorId: string) =>
    apiInstance.get<ActorProfile>(`/actors/${actorId}/profile`),

  upsertPlatformProfile: async (actorId: string, data: UpsertProfileRequest) =>
    apiInstance.put<ActorProfile>(`/actors/${actorId}/profile`, data),

  getProfileSchema: async (overrideProjectId?: string) => {
    const projectId = overrideProjectId ?? env.PROJECT_ID;
    if (projectId) validateProjectKey();
    const url = projectId
      ? `/projects/${projectId}/profile-schema`
      : "/profile-schema";
    return apiInstance.get<ProfileSchema>(url);
  },

  upsertProfileSchema: async (
    data: UpsertProfileSchemaRequest,
    overrideProjectId?: string,
  ) => {
    const projectId = overrideProjectId ?? env.PROJECT_ID;
    if (projectId) validateProjectKey();
    const url = projectId
      ? `/projects/${projectId}/profile-schema`
      : "/profile-schema";
    return apiInstance.put<ProfileSchema>(url, data);
  },

  getActorProfile: async (actorId: string, overrideProjectId?: string) => {
    const projectId = overrideProjectId ?? env.PROJECT_ID;
    return projectId
      ? apiInstance.get<ActorProfile>(`/projects/${projectId}/actors/${actorId}/profile`)
      : apiInstance.get<ActorProfile>(`/actors/${actorId}/profile`);
  },

  getProfileByHandle: async (handle: string) =>
    apiInstance.get<ActorProfile>(
      `/profiles/by-handle/${encodeURIComponent(handle)}`,
      { requiresAuth: false },
    ),

  upsertActorProfile: async (
    actorId: string,
    data: UpsertProfileRequest,
    overrideProjectId?: string,
  ) => {
    const projectId = overrideProjectId ?? env.PROJECT_ID;
    return projectId
      ? apiInstance.put<ActorProfile>(`/projects/${projectId}/actors/${actorId}/profile`, data)
      : apiInstance.put<ActorProfile>(`/actors/${actorId}/profile`, data);
  },

  upsertProjectProfile: async (
    actorId: string,
    data: UpsertProfileRequest,
    overrideProjectId?: string
  ) => {
    const projectId = overrideProjectId ?? env.PROJECT_ID;
    if (projectId) validateProjectKey();

    const url = `/projects/${projectId}/actors/${actorId}/profile`;
    return apiInstance.put<ActorProfile>(url, data);
  },

  health: async () => {
    return apiInstance.get<{ service: string; status: string }>("/health", {
      requiresAuth: false,
    });
  },
});

export type AuthService = ReturnType<typeof createAuthService>;
