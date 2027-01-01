import Building from "~icons/lucide/building-2";
import Folders from "~icons/lucide/folders";
import Key from "~icons/lucide/key-round";
import LayoutDashboard from "~icons/lucide/layout-dashboard";
import Plug from "~icons/lucide/plug";
import Receipt from "~icons/lucide/receipt-text";
import ScrollText from "~icons/lucide/scroll-text";
import Settings from "~icons/lucide/settings-2";
import Store from "~icons/lucide/store";
import TestTube from "~icons/lucide/test-tube-diagonal";
import Undo from "~icons/lucide/undo-2";
import User from "~icons/lucide/user-round";
import Wallet from "~icons/lucide/wallet";
import Webhook from "~icons/lucide/webhook";
import { testMode } from "@/features/testmode/model/enabled";

const simulator = [
  { id: "/admin/simulator", label: "Simulador", icon: TestTube },
] as const;

/** Each of these pages is about the wallet chosen in the header. */
export const walletSections = [
  {
    title: "Pagamentos",
    items: [
      { id: "/admin", label: "Visão geral", icon: LayoutDashboard },
      { id: "/admin/transactions", label: "Transações", icon: Receipt },
      { id: "/admin/refunds", label: "Devoluções", icon: Undo },
      { id: "/admin/sellers", label: "Vendedores", icon: Store },
      { id: "/admin/groups", label: "Grupos", icon: Folders },
    ],
  },
  {
    title: "Carteira",
    items: [
      { id: "/admin/keys", label: "Chaves", icon: Key },
      { id: "/admin/webhooks", label: "Webhooks", icon: Webhook },
      { id: "/admin/collectors", label: "Apps do provedor", icon: Plug },
      { id: "/admin/audit", label: "Auditoria", icon: ScrollText },
      { id: "/admin/settings", label: "Configurações", icon: Settings },
      ...(testMode ? simulator : []),
    ],
  },
] as const;

/** These are about the person, so they are in the menu of the account. */
export const accountPages = [
  { id: "/admin/wallets", label: "Carteiras", icon: Wallet },
  { id: "/admin/organizations", label: "Organizações", icon: Building },
  { id: "/admin/account", label: "Minha conta", icon: User },
] as const;

export const walletPages = walletSections.flatMap((section) => [
  ...section.items,
]);
const pages = [...walletPages, ...accountPages];

/** The page of a menu that a path is in: a payment is in "Transações". */
export function pageOf(path: string) {
  const [, admin, page] = path.split("/");
  const id = page ? `/${admin}/${page}` : `/${admin}`;
  return pages.find((item) => item.id === id);
}
export const isWalletPage = (path: string) =>
  walletPages.some((page) => page.id === pageOf(path)?.id);
