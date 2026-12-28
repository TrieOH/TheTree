import LayoutDashboard from "~icons/lucide/layout-dashboard";
import Wallet from "~icons/lucide/wallet";
import User from "~icons/lucide/user-round";

export const sections = [
  {
    title: "Pagamentos",
    items: [
      { id: "/admin", label: "Visão geral", icon: LayoutDashboard },
      { id: "/admin/wallets", label: "Carteiras", icon: Wallet },
    ],
  },
  {
    title: "Preferências",
    items: [{ id: "/admin/account", label: "Minha conta", icon: User }],
  },
] as const;
