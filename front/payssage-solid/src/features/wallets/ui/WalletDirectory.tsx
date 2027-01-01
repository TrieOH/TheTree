import { Button } from "@trieoh/ui-solid";
import { createSignal, Show } from "solid-js";
import Plus from "~icons/lucide/plus";
import { useConsoleWorkspace } from "@/features/admin/api/useConsoleWorkspace";
import { AdminPage } from "@/features/admin/shell/AdminPage";
import { WalletState } from "@/features/admin/shell/WalletState";
import { useDeletedWallets } from "@/features/deletion/api";
import { DeletedList } from "@/features/deletion/ui/DeletedList";
import { ReceivedOffers } from "@/features/transfers/ui/ReceivedOffers";
import { WalletList } from "./WalletList";
import { CreateWalletDialog } from "./CreateWalletDialog";

export function WalletDirectory() {
  const { search, organization, wallets, may } = useConsoleWorkspace();
  const deleted = useDeletedWallets(() => search().org);
  const [creating, setCreating] = createSignal(false);
  const create = () => setCreating(true);
  const canCreate = () => may("admin");
  const account = () =>
    search().org ? (organization()?.name ?? "Organização") : "Conta pessoal";
  return (
    <AdminPage
      title="Carteiras"
      count={wallets().data?.length}
      description={account()}
    >
      <ReceivedOffers kind="wallet" />
      <WalletState
        action={
          <Show when={canCreate()}>
            <Button onClick={create}>
              <Plus class="size-4" />
              Nova carteira
            </Button>
          </Show>
        }
      >
        <WalletList create={canCreate() ? create : undefined} />
      </WalletState>
      <DeletedList
        items={deleted().data ?? []}
        mayRestore={may("owner")}
      />
      <Show when={canCreate() && creating()}>
        <CreateWalletDialog
          account={account()}
          org={search().org}
          close={() => setCreating(false)}
        />
      </Show>
    </AdminPage>
  );
}
