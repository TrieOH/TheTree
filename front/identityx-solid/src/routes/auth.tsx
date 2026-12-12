import { ThemeToggle } from "@/features/ThemeToggle";
import { createFileRoute, Outlet } from "@tanstack/solid-router";
import { AuthUIProvider } from "@trieoh/identityx-sdk-ts-solid";
import { safeDestination } from "@/features/auth/returnTo";

export const Route = createFileRoute("/auth")({
  head: () => ({ meta: [{ title: "Sign in - IdentityX" }] }),
  validateSearch: (search: {
    redirect?: unknown;
    view?: unknown;
  }): { redirect?: string; view?: "signin" | "signup" } => ({
    redirect: safeDestination(search.redirect),
    view:
      search.view === "signup" || search.view === "signin"
        ? search.view
        : undefined,
  }),
  component: AuthPage,
});

function AuthPage() {
  return (
    <main
      id="main-content"
      lang="en"
      class="ix relative isolate bg-background font-body text-base tracking-[-0.018em] text-foreground"
    >
      <div class="absolute top-4 right-4 z-20">
        <ThemeToggle label="Toggle color theme" />
      </div>
      <AuthUIProvider locale="en">
        <Outlet />
      </AuthUIProvider>
    </main>
  );
}
