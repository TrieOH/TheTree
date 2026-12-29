import { Link } from "@tanstack/solid-router";
import type { Wallet } from "@trieoh/payssage-api/schemas";
import { Card, CopyButton } from "@trieoh/ui-solid";
import { useConsoleWorkspace } from "@/features/admin/api/useConsoleWorkspace";
import {
  EntryGrid,
  entryCard,
  NewEntryCard,
} from "@/features/admin/shell/EntryGrid";
import { feeLabel } from "../model/wallet";
import { Engraving } from "./Engraving";
import { Environment } from "./Environment";

function WalletCard(props: { wallet: Wallet; org?: string }) {
  return (
    <Card class={entryCard.root}>
      <Engraving
        id={props.wallet.id}
        sandbox={props.wallet.sandbox}
        lines={18}
        class="top-0 right-0 h-18 w-3/4 opacity-55 mask-l-from-20% mask-l-to-90%"
      />
      <div class="grid content-center gap-2 px-4 py-4">
        <Link
          to="/admin"
          search={{ org: props.org, wallet: props.wallet.id }}
          title={props.wallet.name}
          class={entryCard.link}
        >
          {props.wallet.name}
        </Link>
        <div class="flex h-5.5 items-center gap-3 text-xs text-muted-foreground">
          <Environment sandbox={props.wallet.sandbox} />
          {feeLabel(props.wallet.fee_bps)}
        </div>
      </div>
      <div class={entryCard.footer}>
        <span class="font-mono" title={props.wallet.id}>
          {props.wallet.id.slice(0, 8)}…{props.wallet.id.slice(-4)}
        </span>
        <CopyButton
          size="sm"
          class="relative -mr-2"
          text={props.wallet.id}
          label={"Copiar ID de " + props.wallet.name}
        />
      </div>
    </Card>
  );
}

export function WalletList(props: { create?: () => void }) {
  const { wallets, search } = useConsoleWorkspace();
  return (
    <EntryGrid<Wallet>
      items={wallets().data ?? []}
      noun="carteiras"
      leading={
        props.create && (
          <NewEntryCard
            title="Nova carteira"
            description="Separe os pagamentos de outro produto"
            onClick={() => props.create?.()}
          />
        )
      }
      card={(wallet) => <WalletCard wallet={wallet} org={search().org} />}
    />
  );
}
