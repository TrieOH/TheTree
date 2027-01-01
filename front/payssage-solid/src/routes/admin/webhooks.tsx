import { createFileRoute, useSearch } from "@tanstack/solid-router";
import { Tabs } from "@trieoh/ui-solid";
import { walletDeps, walletLoader } from "@/features/admin/api/prefetch";
import { WalletPage } from "@/features/admin/shell/WalletPage";
import { endpointsQuery } from "@/features/webhooks/api";
import { webhookSearch } from "@/features/webhooks/model/webhooks";
import { Webhooks } from "@/features/webhooks/ui/Webhooks";
import { useChangeSearch } from "@/shared/lib/use-change-search";

const views = [
  { id: "endpoints", label: "Endpoints" },
  { id: "events", label: "Eventos" },
] as const;

export const Route = createFileRoute("/admin/webhooks")({
  validateSearch: webhookSearch,
  loaderDeps: walletDeps,
  loader: walletLoader((wallet) => [endpointsQuery(wallet.id)]),
  component: WebhooksPage,
});

function WebhooksPage() {
  const search = useSearch({ from: "/admin/webhooks" });
  const change = useChangeSearch(search);
  return (
    <WalletPage
      title="Webhooks"
      description="O Payssage avisa o seu app quando algo muda, e tenta de novo se ele não responder."
      tabs={
        <Tabs
          ariaLabel="Endpoints ou eventos"
          items={views}
          value={search().view === "events" ? "events" : "endpoints"}
          onChange={(view) =>
            change({ view: view === "events" ? view : undefined })
          }
        />
      }
    >
      {(wallet) => <Webhooks wallet={wallet} />}
    </WalletPage>
  );
}
