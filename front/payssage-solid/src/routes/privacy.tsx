import { createFileRoute, Link } from "@tanstack/solid-router";
import { LegalPage } from "@trieoh/front-core-solid";
import { projectId } from "@/features/auth/api/session";

export const Route = createFileRoute("/privacy")({
  component: () => (
    <>
      <Link
        to="/auth"
        class="mx-auto block max-w-3xl px-4 pt-8 text-ink sm:px-8"
      >
        ← Voltar ao login
      </Link>
      <LegalPage locale="pt" kind="privacy_policy" projectId={projectId} />
    </>
  ),
});
