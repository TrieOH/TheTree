import { createFileRoute, Link } from "@tanstack/solid-router";
import { buttonVariants, Loading } from "@trieoh/ui-solid";
import { Show } from "solid-js";
import Unlink from "~icons/lucide/unlink";
import {
  callbackSearchSchema,
  decodeProvider,
} from "@/features/auth/model/search";
import { useProviderCallback } from "@/features/auth/hooks/use-provider-callback";
import { AuthStep } from "@/features/auth/ui/AuthStep";

const names = { google: "Google", github: "GitHub" };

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
      <AuthStep
        icon={<Unlink />}
        title="Não foi possível entrar"
        description={`O acesso pelo ${names[params().provider]} foi cancelado ou demorou demais.`}
      >
        <Link to="/auth" class={buttonVariants({ class: "w-full" })}>
          Tentar novamente
        </Link>
      </AuthStep>
    </Show>
  );
}
