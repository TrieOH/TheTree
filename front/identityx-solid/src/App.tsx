import { startBrowserTracing } from "@trieoh/front-core/tracing";
import {
  AccountGate,
  AuthenticatedPostHogProvider,
  TanStackQueryProvider,
} from "@trieoh/front-core-solid";
import { RouterProvider, createRouter } from "@tanstack/solid-router";
import { configureApiClient, createOrvalTransport } from "@trieoh/api-client";
import { createBffAuthAdapter, createBffProxyFetchers, httpBffTransport } from "@trieoh/front-core/auth/bff/client";
import { defaultTokenStore } from "@trieoh/identityx-sdk-ts";
import { AuthProvider } from "@trieoh/identityx-sdk-ts-solid";
import { appQueryClient } from "./shared/lib/query-client";
import { RouteError } from "./features/admin/shell/RouteError";
import { GatePage } from "./features/auth/ui/GatePage";
import { reportCrash, startCrashReports } from "./shared/lib/crashes";
import { legalUrls } from "./shared/lib/legal-urls";
import { postHogConfig } from "./shared/lib/posthog";
import { routeTree } from "./routeTree.gen";
import "./App.css";

const apiURL =
  import.meta.env.VITE_API_URL ||
  (import.meta.env.DEV ? "http://localhost:8080" : undefined);

startCrashReports({
  app: "identityx",
  version: import.meta.env.VITE_APP_VERSION,
  key: postHogConfig.key,
  host: postHogConfig.host,
});

if (import.meta.env.VITE_TRACING_ENABLED === "true") {
  void startBrowserTracing("identityx-web", apiURL);
}

const authAdapter = createBffAuthAdapter(httpBffTransport);
const { authFetcher } = createBffProxyFetchers(httpBffTransport);
const transport = createOrvalTransport(authFetcher);
configureApiClient({ baseURL: "", transport, publicTransport: transport });

// Older Solid builds stored tokens in browser storage. Only the BFF session
// is used after the cutover.
if (typeof window !== "undefined") defaultTokenStore.clear();

const router = createRouter({
  routeTree,
  defaultPreload: "intent",
  defaultErrorComponent: RouteError,
  defaultOnCatch: (error) => reportCrash(error),
});

declare module "@tanstack/solid-router" {
  interface Register {
    router: typeof router;
  }
}

export default function App() {
  return (
    <TanStackQueryProvider client={appQueryClient}>
      <AuthProvider
        isProjectMode={false}
        baseURL={apiURL}
        adapter={authAdapter}
        waitSession={false}
      >
        <AuthenticatedPostHogProvider config={postHogConfig}>
          <AccountGate
            locale="en"
            legalUrls={legalUrls}
            page={GatePage}
          >
            <RouterProvider router={router} />
          </AccountGate>
        </AuthenticatedPostHogProvider>
      </AuthProvider>
    </TanStackQueryProvider>
  );
}
