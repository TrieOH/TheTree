import { requireAuth } from "@/features/auth/model/route-guard";
import { createFileRoute, Navigate, Link } from "@tanstack/solid-router";
import { useAuth } from "@trieoh/identityx-sdk-ts-solid";
import { useLogout } from "@/features/auth/hooks/use-logout";
import { Button } from "@trieoh/ui-solid";
import { Show } from "solid-js";
import { Brand, ThemeToggle } from "@/shared/ui/Brand";
import { useTheme } from "@/shared/lib/theme";

export const Route = createFileRoute("/admin")({
  beforeLoad: requireAuth,
  component: Account,
});

function Account() {
  const { auth, isAuthenticated } = useAuth();
  const theme = useTheme();
  const { busy, logout } = useLogout();
  return (
    <Show when={isAuthenticated()} fallback={<Navigate to="/auth" replace />}>
      <main
        id="main-content"
        tabindex={-1}
        class="container mx-auto px-5 sm:px-8 xl:max-w-6xl"
      >
        <header class="flex items-center justify-between border-b border-border py-5">
          <Brand />
          <ThemeToggle light={theme.light()} toggle={theme.toggle} />
        </header>
        <section class="mx-auto max-w-md py-20">
          <h1 class="font-heading text-3xl font-semibold">Minha conta</h1>
          <p class="mt-3 mb-8 text-muted-foreground">{auth.profile()?.email}</p>
          <Show when={!auth.profile()?.verified_at}>
            <Link
              to="/auth/verify"
              class="mb-5 block text-sm text-ink underline"
            >
              Reenviar e-mail de verificação
            </Link>
          </Show>
          <Button variant="outline" disabled={busy()} onClick={logout}>
            Sair da conta
          </Button>
        </section>
      </main>
    </Show>
  );
}
