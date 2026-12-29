import { useNavigate } from "@tanstack/solid-router";
import {
  Button,
  CommandPalette,
  Kbd,
  type CommandItem,
} from "@trieoh/ui-solid";
import { createMemo, createSignal } from "solid-js";
import Building from "~icons/lucide/building-2";
import Receipt from "~icons/lucide/receipt-text";
import Search from "~icons/lucide/search";
import User from "~icons/lucide/user-round";
import Wallet from "~icons/lucide/wallet";
import { useOrderSearch } from "@/features/transactions/api/useOrderSearch";
import { useConsoleWorkspace } from "../api/useConsoleWorkspace";
import { accountPages, walletPages } from "../model/navigation";

/** Other words people look for a page by. */
const words: Record<string, string[]> = {
  "/admin": ["início", "resumo", "painel"],
  "/admin/transactions": ["pagamentos", "vendas", "pedidos", "gráficos"],
  "/admin/refunds": ["reembolso", "estorno", "disputas", "chargeback"],
  "/admin/sellers": ["mercado pago", "conectar"],
  "/admin/groups": ["eventos", "campanhas"],
  "/admin/keys": ["api", "token"],
  "/admin/webhooks": ["endpoints", "eventos", "entregas"],
  "/admin/collectors": ["collector", "credenciais", "stripe", "taxa"],
  "/admin/simulator": ["test mode", "teste"],
  "/admin/audit": ["histórico", "log"],
  "/admin/settings": ["taxa", "sandbox", "produção", "doações", "transferir", "excluir"],
  "/admin/wallets": ["restaurar", "excluídas"],
  "/admin/organizations": ["equipe", "convites", "membros", "restaurar"],
  "/admin/account": ["perfil", "sair", "e-mail", "encerrar"],
};

/** Everything there is to open, from anywhere, by typing a part of its name. */
export function GoTo() {
  const workspace = useConsoleWorkspace();
  const navigate = useNavigate();
  const orders = useOrderSearch();
  const [open, setOpen] = createSignal(false);
  const wallets = () => workspace.wallets().data ?? [];
  const items = createMemo((): CommandItem[] => [
    ...[...walletPages, ...accountPages].map(({ id, label, icon: Icon }) => ({
      id: id.replaceAll("/", "-"),
      group: "Páginas",
      label,
      keywords: words[id],
      icon: <Icon />,
      onSelect: () => void navigate({ to: id, search: workspace.search() }),
    })),
    ...(wallets().length > 1
      ? [
          {
            id: "every-transaction",
            group: "Páginas",
            label: "Transações de todas as carteiras",
            keywords: ["consolidado", "total", "gráficos"],
            icon: <Receipt />,
            onSelect: () =>
              void navigate({
                to: "/admin/transactions",
                search: { ...workspace.search(), view: "all" },
              }),
          },
        ]
      : []),
    ...wallets()
      .filter((wallet) => wallet.id !== workspace.wallet()?.id)
      .map((wallet) => ({
        id: wallet.id,
        group: "Mudar de carteira",
        label: wallet.name,
        description: wallet.sandbox ? "Sandbox" : undefined,
        icon: <Wallet />,
        onSelect: () => void workspace.changeWallet(wallet.id),
      })),
    ...[
      { id: "", name: "Conta pessoal" },
      ...(workspace.organizations().data ?? []),
    ]
      .filter(({ id }) => id !== (workspace.search().org ?? ""))
      .map(({ id, name }) => ({
        id: id || "personal",
        group: "Mudar de organização",
        label: name,
        icon: id ? <Building /> : <User />,
        onSelect: () => void workspace.changeOrganization(id),
      })),
  ]);
  /** An order is only known by the server, so any text may be one. */
  const orderItem = (text: string): CommandItem[] =>
    wallets().length
      ? [
          {
            id: "order",
            group: "Transações",
            label: `Abrir o pedido “${text}”`,
            description: `Em ${
              wallets().length > 1 ? "todas as carteiras" : wallets()[0].name
            }, pelo ID do pedido ou da transação`,
            icon: <Receipt />,
            onSelect: () =>
              void orders.find(
                wallets().map((wallet) => wallet.id),
                text,
              ),
          },
        ]
      : [];
  return (
    <>
      <Button
        variant="outline"
        aria-label="Ir para"
        title="Ir para uma página, carteira ou pedido"
        class="gap-2 font-normal text-muted-foreground max-xl:size-9 max-xl:border-transparent max-xl:bg-transparent max-xl:px-0 xl:mr-1.5 xl:pr-2"
        onClick={() => setOpen(true)}
      >
        <Search class="size-4" aria-hidden="true" />
        <span class="max-xl:hidden">Ir para…</span>
        <span class="ml-3 max-xl:hidden" aria-hidden="true">
          <Kbd keys={{ key: "k", modifiers: ["Mod"] }} />
        </span>
      </Button>
      <CommandPalette
        open={open()}
        onOpenChange={setOpen}
        title="Ir para"
        placeholder="Página, carteira ou pedido"
        items={items()}
        itemsFor={orderItem}
        resultsHeight={380}
      />
    </>
  );
}
