import type { Wallet } from "@trieoh/payssage-api/schemas";
import { toast } from "@trieoh/ui-solid";
import { Show } from "solid-js";
import { useConsoleWorkspace } from "@/features/admin/api/useConsoleWorkspace";
import { fileSlug } from "@/shared/lib/download";
import { SaveFileButton } from "@/shared/ui/SaveFileButton";
import { paymentsFile } from "../api";
import type { Scope } from "../model/search";

/** Everything of the period and the group. The file has no other filters. */
export function ExportButton(props: { wallet: Wallet; scope: Scope }) {
  const { may } = useConsoleWorkspace();
  const load = () => {
    const { since, until, group_id } = props.scope.params;
    return paymentsFile(props.wallet.id, {
      since,
      until,
      group_id,
      sandbox: props.wallet.sandbox,
    });
  };
  function explain() {
    const { method, seller_id } = props.scope.params;
    if (method || seller_id || props.scope.status)
      toast.info("O arquivo traz todos os pagamentos do período", {
        description:
          "Status, método e vendedor vêm em colunas, para filtrar na planilha.",
      });
  }
  return (
    <Show when={may("finance")}>
      <SaveFileButton
        name={`transacoes-${fileSlug(props.wallet.name)}`}
        load={load}
        onSaved={explain}
      />
    </Show>
  );
}
