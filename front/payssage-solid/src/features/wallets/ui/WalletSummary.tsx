import { CopyButton } from "@trieoh/ui-solid";
import type { Wallet } from "@trieoh/payssage-api/schemas";

export function WalletSummary(props: { wallet: Wallet }) {
  return (
    <section class="rounded-xl border border-border bg-card">
      <div class="p-6 sm:p-8">
        <p class="mb-4 font-mono text-xs uppercase tracking-widest text-muted-foreground">
          Carteira selecionada
        </p>
        <div class="flex flex-wrap items-center gap-3">
          <h2 class="font-heading text-3xl font-semibold tracking-tight">
            {props.wallet.name}
          </h2>
        </div>
        <div class="mt-3 flex items-center gap-2 text-muted-foreground">
          <code class="text-xs wrap-anywhere">{props.wallet.id}</code>
          <CopyButton label="Copiar ID da carteira" text={props.wallet.id} />
        </div>
      </div>
      <dl class="grid divide-y divide-border border-t border-border sm:grid-cols-3 sm:divide-x sm:divide-y-0 [&>div]:p-6 sm:[&>div]:p-8 [&_dt]:text-sm [&_dt]:text-muted-foreground [&_dd]:mt-2 [&_dd]:font-semibold">
        <div>
          <dt>Taxa da carteira</dt>
          <dd>
            {(props.wallet.fee_bps / 10000).toLocaleString("pt-BR", {
              style: "percent",
              maximumFractionDigits: 2,
            })}
          </dd>
        </div>
        <div>
          <dt>Reembolsos</dt>
          <dd>{props.wallet.refunds_allowed ? "Permitidos" : "Desativados"}</dd>
        </div>
        <div>
          <dt>Doações</dt>
          <dd>
            {props.wallet.donations_allowed ? "Permitidas" : "Desativadas"}
          </dd>
        </div>
      </dl>
    </section>
  );
}
