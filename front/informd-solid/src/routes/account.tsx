import { createFileRoute } from "@tanstack/solid-router";
import { AccountActions } from "@trieoh/front-core-solid";
import { requireAuth } from "@/features/auths/lib/route-guard";

export const Route = createFileRoute("/account")({
  beforeLoad: (ctx) => requireAuth(ctx),
  component: () => (
    <main class="mx-auto max-w-xl p-8">
      <h1>Account</h1>
      <AccountActions locale="en" onSignOut={() => location.replace("/")} />
      <a href="/admin">Back</a>
    </main>
  ),
});
