import { ThemeToggle } from "@/features/ThemeToggle";
import { createFileRoute, Outlet } from "@tanstack/solid-router";
import { AuthUIProvider } from "@trieoh/identityx-sdk-ts-solid";
import { safeDestination } from "@/features/auth/returnTo";
import { authComponents } from "@/features/auth/ui";

export const Route = createFileRoute("/auth")({
  head: () => ({ meta: [{ title: "Entrar - IdentityX" }] }),
  validateSearch: (search: { redirect?: unknown }): { redirect?: string } => ({
    redirect: safeDestination(search.redirect),
  }),
  component: AuthPage,
});

function AuthPage() {
  return (
    <main
      id="main-content"
      lang="pt-BR"
      class="ix relative isolate bg-background font-body text-base tracking-[-0.018em] text-foreground"
    >
      <div class="absolute top-4 right-4 z-20">
        <ThemeToggle label="Alternar tema" />
      </div>
      <AuthUIProvider components={authComponents}>
        <Outlet />
      </AuthUIProvider>
    </main>
  );
}
