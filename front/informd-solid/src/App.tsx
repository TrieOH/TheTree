import { RouterProvider, createRouter } from "@tanstack/solid-router";
import {
  configureApiClient,
  createAppFetchers,
  createOrvalTransport,
} from "@trieoh/api-client";
import {
  createBffAuthAdapter,
  createBffProxyFetchers,
} from "@trieoh/front-core/auth/bff/client";
import {
  AccountGate,
  AuthenticatedPostHogProvider,
  TanStackQueryProvider,
} from "@trieoh/front-core-solid";
import type { RouterSession } from "@trieoh/front-core-solid";
import { AuthProvider, useAuth } from "@trieoh/identityx-sdk-ts-solid";
import { Loading } from "@trieoh/ui-solid";
import { onSettled, untrack } from "solid-js";
import { bffTransport } from "@/features/auths/api/bff-client";
import { appQueryClient } from "@/shared/lib/query-client";
import { ThemeProvider } from "@/shared/lib/theme";
import { NotFoundPage } from "@/shared/ui/route-status";
import { routeTree } from "./routeTree.gen";
import "./App.css";

const authProjectId = import.meta.env.VITE_TRIEOH_AUTH_PROJECT_ID;

// Public traffic (the answerable form, submissions) goes straight to the API;
// anything authenticated goes through the BFF, which holds the session.
const { publicFetcher } = createAppFetchers({
  apiURL: import.meta.env.VITE_API_URL ?? "http://localhost:8083",
  authAPIURL: import.meta.env.VITE_AUTH_API_URL,
});

const { authFetcher } = createBffProxyFetchers(bffTransport, {
  routeAccountRequests: true,
  projectId: authProjectId,
});

// Generated @trieoh/informd-api endpoints: authenticated by default, and
// `{ public: true }` for the public routes.
configureApiClient({
  baseURL: "",
  transport: createOrvalTransport(authFetcher),
  publicTransport: createOrvalTransport(publicFetcher),
});

const authAdapter = createBffAuthAdapter(bffTransport, {
  projectId: authProjectId,
});

const router = createRouter({
  routeTree,
  defaultPreload: "intent",
  scrollRestoration: true,
  defaultPendingMs: 500,
  defaultPendingMinMs: 300,
  defaultNotFoundComponent: NotFoundPage,
  context: {
    session: undefined as RouterSession | undefined,
  },
  defaultPendingComponent: () => (
    <Loading label="Loading…" layout="stacked" class="min-h-64 px-6 py-12" />
  ),
});

declare module "@tanstack/solid-router" {
  interface Register {
    router: typeof router;
  }
}

export default function App() {
  return (
    <TanStackQueryProvider client={appQueryClient}>
      <ThemeProvider>
        <AuthProvider
          baseURL={import.meta.env.VITE_AUTH_API_URL}
          projectId={authProjectId}
          adapter={authAdapter}
          fallback={<div class="h-screen w-screen bg-background" />}
        >
          <AuthenticatedPostHogProvider
            config={{
              key: import.meta.env.VITE_POSTHOG_KEY,
              host: import.meta.env.VITE_POSTHOG_HOST,
            }}
          >
            <AuthenticatedApp />
          </AuthenticatedPostHogProvider>
        </AuthProvider>
      </ThemeProvider>
    </TanStackQueryProvider>
  );
}

// Outside the gate, which shows its own screens in place of the router (no
// password yet, banned account): the boot cover has to go for those too.
function AuthenticatedApp() {
  onSettled(() => {
    document.getElementById("boot")?.remove();
  });

  return (
    <AccountGate
      locale="en"
      projectId={authProjectId}
      legalUrls={{ terms: "/terms", privacy_policy: "/privacy" }}
      subscribePath={(update) => router.subscribe("onResolved", update)}
      publicPath={(path) =>
        path.startsWith("/view/") || path.startsWith("/auth/")
      }
      onSignOut={() => window.location.replace("/")}
    >
      <RouterHost />
    </AccountGate>
  );
}

// <AuthProvider> only renders its children once the session has settled, so
// `isAuthenticated` is final here. Seeding it into the router context makes it
// visible to the very first `beforeLoad`; otherwise the guards run against
// `session: undefined` and bounce signed-in users to the sign-in page.
function RouterHost() {
  const auth = useAuth();

  return (
    <RouterProvider
      router={router}
      context={{
        session: {
          service: auth.auth,
          isAuthenticated: untrack(auth.isAuthenticated),
        },
      }}
    />
  );
}
