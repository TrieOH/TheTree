import { RouterProvider, createRouter } from "@tanstack/solid-router";
import { AuthProvider } from "@trieoh/identityx-sdk-ts-solid";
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
    <AuthProvider
      isProjectMode={false}
      baseURL={
        import.meta.env.VITE_API_URL ||
        (import.meta.env.DEV ? "http://localhost:8080" : undefined)
      }
      waitSession={false}
    >
      <RouterProvider router={router} />
    </AuthProvider>
  );
}
