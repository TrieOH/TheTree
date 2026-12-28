import {
  configureApiClient,
  createAppFetchers,
  createOrvalTransport,
} from "@trieoh/api-client";
import {
  createBffAuthAdapter,
  createBffProxyFetchers,
  httpBffTransport,
} from "@trieoh/front-core/auth/bff/client";

export const projectId = import.meta.env.VITE_TRIEOH_AUTH_PROJECT_ID;
export const authAdapter = createBffAuthAdapter(httpBffTransport, {
  projectId,
});

const { publicFetcher } = createAppFetchers({
  apiURL: import.meta.env.VITE_API_URL,
  authAPIURL: import.meta.env.VITE_AUTH_API_URL,
});
const { authFetcher } = createBffProxyFetchers(httpBffTransport, {
  routeAccountRequests: true,
  projectId,
});
configureApiClient({
  baseURL: "",
  transport: createOrvalTransport(authFetcher),
  publicTransport: createOrvalTransport(publicFetcher),
});
