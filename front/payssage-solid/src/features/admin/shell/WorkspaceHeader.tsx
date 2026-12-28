import { Button, Combobox, Badge } from "@trieoh/ui-solid";
import Menu from "~icons/lucide/menu";
import { Show } from "solid-js";
import { useTheme } from "@/shared/lib/theme";
import { ThemeToggle } from "@/shared/ui/Brand";
import { useConsoleWorkspace } from "../api/useConsoleWorkspace";

export function Environment(props: { sandbox: boolean }) {
  return (
    <Badge variant={props.sandbox ? "accent" : "outline"}>
      {props.sandbox ? "Sandbox" : "Produção"}
    </Badge>
  );
}

export function WorkspaceHeader(props: { openMenu: () => void }) {
  const theme = useTheme();
  const workspace = useConsoleWorkspace();
  return (
    <header class="flex flex-wrap items-center gap-2 border-b border-border bg-card px-3 py-3 sm:gap-4 sm:px-6">
      <Button
        variant="ghost"
        size="icon"
        aria-label="Abrir menu"
        class="lg:hidden"
        onClick={props.openMenu}
      >
        <Menu />
      </Button>
      <div class="min-w-0 flex-1 sm:max-w-60">
        <Combobox
          aria-label="Organização"
          placeholder="Organização"
          searchPlaceholder="Buscar organização"
          value={workspace.search().org ?? "personal"}
          options={[
            { value: "personal", label: "Conta pessoal" },
            ...(workspace.organizations().data ?? []).map((org) => ({
              value: org.id,
              label: org.name,
            })),
          ]}
          onChange={(value) =>
            void workspace.changeOrganization(value === "personal" ? "" : value)
          }
        />
      </div>
      <div class="order-last flex w-full min-w-0 items-center gap-3 sm:order-none sm:w-auto sm:flex-1">
        <div class="min-w-0 flex-1 sm:max-w-64">
          <Combobox
            aria-label="Carteira"
            placeholder={
              workspace.wallets().isPending
                ? "Carregando…"
                : "Selecionar carteira"
            }
            searchPlaceholder="Buscar carteira"
            disabled={!workspace.wallets().data?.length}
            value={workspace.wallet()?.id}
            options={(workspace.wallets().data ?? []).map((w) => ({
              value: w.id,
              label: w.name,
              description: w.sandbox ? "Sandbox" : "Produção",
            }))}
            onChange={(value) => void workspace.changeWallet(value)}
          />
        </div>
        <Show when={workspace.wallet()}>
          {(wallet) => <Environment sandbox={wallet().sandbox} />}
        </Show>
      </div>
      <div class="ml-auto">
        <ThemeToggle light={theme.light()} toggle={theme.toggle} />
      </div>
    </header>
  );
}
