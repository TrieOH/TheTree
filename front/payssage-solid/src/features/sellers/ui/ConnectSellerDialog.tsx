import { Link } from "@tanstack/solid-router";
import { useQuery } from "@trieoh/front-core-solid";
import type { Wallet } from "@trieoh/payssage-api/schemas";
import { Button, Callout, Dialog, Skeleton } from "@trieoh/ui-solid";
import { createSignal, For, Show } from "solid-js";
import ArrowUpRight from "~icons/lucide/arrow-up-right";
import { useConsoleWorkspace } from "@/features/admin/api/useConsoleWorkspace";
import { QueryState } from "@/features/admin/shell/QueryState";
import { methods } from "@/features/transactions/model/transactions";
import { problemId } from "@/shared/lib/api-response";
import { providerName } from "@/shared/lib/providers";
import { act, ask } from "@/shared/lib/act";
import { connectUrl, providersQuery } from "../api";

export const connectProblems = {
  "collector-needed":
    "Esta carteira ainda não tem um app no provedor para conectar vendedores.",
  "sandbox-keys-needed":
    "O app desta carteira ainda não tem as chaves do modo sandbox.",
  "unsupported-provider": "O Payssage não aceita mais esse provedor.",
};

/** Picks a provider and goes to its site, which brings the person back here. */
export function ConnectSellerDialog(props: {
  wallet: Wallet;
  close: () => void;
}) {
  const providers = useQuery(providersQuery);
  const [going, setGoing] = createSignal("");
  const { search, may } = useConsoleWorkspace();
  const [error, setError] = createSignal("");
  const [needsApp, setNeedsApp] = createSignal(false);
  async function connect(provider: string) {
    setGoing(provider);
    setError("");
    await act(
      ask(
        () => connectUrl(provider, props.wallet),
        "Não foi possível abrir o provedor. Tente de novo.",
        connectProblems,
      ),
      {
        after: (url) => window.location.assign(url),
        onProblem: (text, cause) => {
          setGoing("");
          setNeedsApp(
            ["collector-needed", "sandbox-keys-needed"].includes(
              problemId(cause) ?? "",
            ),
          );
          setError(text);
        },
      },
    );
  }
  return (
    <Dialog
      open
      class="sm:max-w-115"
      title="Conectar vendedor"
      description="Quem recebe entra na própria conta do provedor e autoriza. Depois volta para esta página."
      closable={!going()}
      preventClose={Boolean(going())}
      onOpenChange={(open) => {
        if (!open) props.close();
      }}
    >
      <div class="grid gap-3">
        <QueryState
          query={providers()}
          noun="os provedores"
          skeleton={<Skeleton class="h-16 w-full rounded-lg" />}
        >
          <For each={providers().data}>
            {(item) => (
              <Button
                variant="outline"
                class="h-auto justify-between gap-3 px-4 py-3 text-left"
                disabled={Boolean(going())}
                onClick={() => void connect(item.provider)}
              >
                <span>
                  <span class="block font-semibold">
                    {providerName(item.provider)}
                  </span>
                  <span class="mt-0.5 block text-xs font-normal text-muted-foreground">
                    {item.methods.map((method) => methods[method]).join(" e ")}
                    {item.seller_signs_up
                      ? ". O vendedor cria uma conta nova"
                      : ""}
                  </span>
                </span>
                <Show
                  when={going() !== item.provider}
                  fallback={<span class="text-xs">Abrindo…</span>}
                >
                  <ArrowUpRight class="size-4 shrink-0" />
                </Show>
              </Button>
            )}
          </For>
        </QueryState>
        <Show when={props.wallet.sandbox}>
          <Callout shape="soft">
            Esta carteira está em sandbox: conecte uma conta de teste.
          </Callout>
        </Show>
        <Show when={error()}>
          <p
            role="alert"
            class="text-sm text-destructive dark:text-destructive-foreground"
          >
            {error()}
            <Show when={needsApp() && may("admin")}>
              {" "}
              <Link
                to="/admin/collectors"
                search={search()}
                class="font-medium underline underline-offset-4"
              >
                Abrir apps do provedor
              </Link>
            </Show>
          </p>
        </Show>
      </div>
    </Dialog>
  );
}
