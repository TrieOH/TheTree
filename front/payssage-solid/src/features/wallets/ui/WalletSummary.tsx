import type { Wallet } from "@trieoh/payssage-api/schemas";
import { cn } from "@trieoh/ui-solid";
import Percent from "~icons/lucide/percent";
import Refund from "~icons/lucide/undo-2";
import Heart from "~icons/lucide/heart";
import { PageBand } from "@/features/admin/shell/PageBand";
import { feeLabel } from "../model/wallet";
import { Environment } from "./Environment";

function Fact(props: { icon: typeof Percent; label: string; off?: boolean }) {
  const Icon = props.icon;
  return (
    <span
      class={cn(
        "inline-flex items-center gap-1.5",
        props.off && "max-sm:hidden",
      )}
    >
      <Icon class="size-3.5 shrink-0" aria-hidden="true" />
      {props.label}
    </span>
  );
}

export function WalletSummary(props: { wallet: Wallet }) {
  return (
    <PageBand
      title={props.wallet.name}
      id={props.wallet.id}
      copyLabel="Copiar ID da carteira"
      badge={<Environment sandbox={props.wallet.sandbox} />}
      art={{ id: props.wallet.id, sandbox: props.wallet.sandbox }}
    >
      <Fact icon={Percent} label={feeLabel(props.wallet.fee_bps)} />
      <Fact
        icon={Refund}
        label={
          props.wallet.refunds_allowed
            ? "Devoluções permitidas"
            : "Devoluções desativadas"
        }
      />
      <Fact
        icon={Heart}
        label={
          props.wallet.donations_allowed
            ? "Doações permitidas"
            : "Doações desativadas"
        }
      />
    </PageBand>
  );
}
