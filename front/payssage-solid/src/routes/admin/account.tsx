import { createFileRoute, Link } from "@tanstack/solid-router";
import { useAuth } from "@trieoh/identityx-sdk-ts-solid";
import { useLogout } from "@/features/auth/hooks/use-logout";
import { Button, PageHeader } from "@trieoh/ui-solid";
import { Show } from "solid-js";
export const Route = createFileRoute("/admin/account")({ component: Account });
function Account() {
  const { auth } = useAuth();
  const { busy, logout } = useLogout();
  return (
    <section>
      <PageHeader title="Minha conta" />
      <p class="mt-3 mb-8 text-muted-foreground">{auth.profile()?.email}</p>
      <Show when={!auth.profile()?.verified_at}>
        <Link to="/auth/verify" class="mb-5 block text-sm text-ink underline">
          Reenviar e-mail de verificação
        </Link>
      </Show>
      <Button variant="outline" disabled={busy()} onClick={logout}>
        Sair da conta
      </Button>
    </section>
  );
}
