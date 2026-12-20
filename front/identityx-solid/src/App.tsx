import { AccountGate } from "@trieoh/front-core-solid";
import { RouterProvider, createRouter } from "@tanstack/solid-router";
import { TanStackQueryProvider } from "@trieoh/front-core-solid";
import { AuthProvider } from "@trieoh/identityx-sdk-ts-solid";
import { appQueryClient } from "./shared/lib/query-client";
import { routeTree } from "./routeTree.gen";
import "./App.css";

const router = createRouter({ routeTree, defaultPreload: "intent" });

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
        baseURL={
          import.meta.env.VITE_API_URL ||
          (import.meta.env.DEV ? "http://localhost:8080" : undefined)
        }
        waitSession={false}
      >
        <AccountGate locale="en">
          <RouterProvider router={router} />
        </AccountGate>
      </AuthProvider>
    </TanStackQueryProvider>
  );
}
