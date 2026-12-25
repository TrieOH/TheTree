import {
  type AccountRequest,
  observeIdentityResult,
} from "@trieoh/front-core/auth/bff/client";
import { createTanStackIdentityXAuthProviderAdapter } from "@trieoh/front-core-react";

import { env } from "#/env";
import {
  authenticatedProxyServerFn,
  loginServerFn,
  logoutServerFn,
  refreshServerFn,
  registerServerFn,
  restoreSessionServerFn,
  setPasswordServerFn,
} from "./server-functions";
export const accountRequest: AccountRequest = (input) =>
  authenticatedProxyServerFn({ data: input }).then(observeIdentityResult);
export const identityXAuthAdapter = createTanStackIdentityXAuthProviderAdapter(
  {
    setPassword: setPasswordServerFn,
    request: authenticatedProxyServerFn,
    login: loginServerFn,
    register: registerServerFn,
    logout: () => logoutServerFn(),
    refresh: () => refreshServerFn(),
    restore: () => restoreSessionServerFn(),
  },
  { projectId: env.VITE_TRIEOH_AUTH_PROJECT_ID },
);
