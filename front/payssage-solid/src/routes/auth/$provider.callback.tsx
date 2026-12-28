import { createFileRoute, Link } from "@tanstack/solid-router";
import { Loading } from "@trieoh/ui-solid";
import { Show } from "solid-js";
import {
  callbackSearchSchema,
  decodeProvider,
} from "@/features/auth/model/search";
import { useProviderCallback } from "@/features/auth/hooks/use-provider-callback";

export const Route = createFileRoute("/auth/$provider/callback")({
  params: {
    parse: ({ provider }) => ({ provider: decodeProvider(provider) }),
  },
  validateSearch: callbackSearchSchema,
  component: Callback,
});

function Callback() {
  const params = Route.useParams();
  const search = Route.useSearch();
  const failed = useProviderCallback(() => ({
    ...search(),
    provider: params().provider,
  }));
  return (
    <Show when={failed()} fallback={<Loading label="Concluindo login…" />}>
      <p>Não foi possível concluir o login.</p>
      <Link to="/auth" class="text-ink underline">
        Tentar novamente
      </Link>
    </Show>
  );
}
