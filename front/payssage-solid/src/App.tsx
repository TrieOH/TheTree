import { Toaster, WaveSpinnerLoading } from "@trieoh/ui-solid";
import { AccountGate, TanStackQueryProvider } from "@trieoh/front-core-solid";
import { AuthProvider, useAuth } from "@trieoh/identityx-sdk-ts-solid";
import { onSettled } from "solid-js";
import { createRouter, RouterProvider } from "@tanstack/solid-router";
import { authAdapter, projectId } from "@/features/auth/api/session";
import { legalUrls } from "@/shared/lib/legal-urls";
import { setUpForms } from "@/shared/lib/forms";
import { appQueryClient } from "@/shared/lib/query-client";
import { RouteError } from "@/shared/ui/RouteError";
import { routeTree } from "./routeTree.gen";
import "./App.css";

setUpForms(appQueryClient);

const router = createRouter({
  routeTree,
  defaultPreload: "intent",
  defaultErrorComponent: RouteError,
  context: { session: undefined },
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
        baseURL={import.meta.env.VITE_AUTH_API_URL}
        projectId={projectId}
        adapter={authAdapter}
        fallback={<WaveSpinnerLoading text="Carregando..." />}
      >
        <RouterHost />
      </AuthProvider>
      <Toaster />
    </TanStackQueryProvider>
  );
}

function RouterHost() {
  const { auth, isAuthenticated } = useAuth();
  onSettled(() => {
    document.getElementById("boot")?.remove();
  });
  return (
    <AccountGate
      locale="pt"
      projectId={projectId}
      legalUrls={legalUrls}
      subscribePath={(update) => router.subscribe("onResolved", update)}
      publicPath={(path) => !/^\/admin(?:\/|$)/.test(path)}
    >
      <RouterProvider
        router={router}
        context={{
          session: {
            service: auth,
            get isAuthenticated() {
              return isAuthenticated();
            },
          },
        }}
      />
    </AccountGate>
  );
}
