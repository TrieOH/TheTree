import { Button, cn } from "@trieoh/ui-solid";
import { useLocation } from "@tanstack/solid-router";
import { WalletSwitcher } from "./WalletSwitcher";
import { OrganizationSwitcher } from "./OrganizationSwitcher";
import Menu from "~icons/lucide/menu";
import { Show } from "solid-js";
import { useTheme } from "@/shared/lib/theme";
import { ThemeToggle } from "@/shared/ui/Brand";
import { useConsoleWorkspace } from "../api/useConsoleWorkspace";
import { isWalletPage } from "../model/navigation";
import { Notifications } from "@/features/notifications/ui/Notifications";
import { AccountMenu } from "./AccountMenu";
import { pageWidth } from "./AdminPage";
import { GoTo } from "./GoTo";

export function WorkspaceHeader(props: { openMenu: () => void }) {
  const theme = useTheme();
  const workspace = useConsoleWorkspace();
  const location = useLocation();
  const showWallet = () =>
    !!workspace.wallets().data?.length && isWalletPage(location().pathname);
  const sandbox = () => showWallet() && !!workspace.wallet()?.sandbox;
  return (
    <header
      class={cn(
        "sticky top-0 z-20 h-16 border-b bg-card",
        // Nothing here is real money, on any page of the wallet.
        sandbox() ? "border-dashed border-accent" : "border-border",
      )}
    >
      <div class={cn(pageWidth, "flex h-full items-center gap-1 sm:gap-1.5")}>
        <Button
          variant="ghost"
          size="icon"
          aria-label="Abrir menu"
          class="-ml-2 shrink-0 lg:hidden"
          onClick={props.openMenu}
        >
          <Menu />
        </Button>
        <div class="flex min-w-0 items-center gap-0.5 sm:gap-1.5 lg:-ml-2.5">
          <OrganizationSwitcher compact={showWallet()} />
          <Show when={showWallet()}>
            <span class="text-muted-foreground" aria-hidden="true">
              /
            </span>
            <WalletSwitcher />
          </Show>
        </div>
        <div class="ml-auto flex shrink-0 items-center gap-0.5">
          <GoTo />
          <div class="max-sm:hidden">
            <ThemeToggle light={theme.light()} toggle={theme.toggle} />
          </div>
          <Notifications />
          <AccountMenu light={theme.light()} toggleTheme={theme.toggle} />
        </div>
      </div>
    </header>
  );
}
