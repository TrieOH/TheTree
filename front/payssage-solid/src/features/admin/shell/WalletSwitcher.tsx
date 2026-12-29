import { Link } from "@tanstack/solid-router";
import { SearchInput } from "@trieoh/ui-solid";
import { createSignal, For, Show } from "solid-js";
import Wallet from "~icons/lucide/wallet";
import { Environment } from "@/features/wallets/ui/Environment";
import { useConsoleWorkspace } from "../api/useConsoleWorkspace";
import { Switcher, SwitcherOption, switcherLink } from "./Switcher";

export function WalletSwitcher() {
  const { wallet, wallets, changeWallet, search } = useConsoleWorkspace();
  const [query, setQuery] = createSignal("");
  const options = () => wallets().data ?? [];
  const matches = () =>
    options().filter((item) =>
      item.name.toLowerCase().includes(query().trim().toLowerCase()),
    );
  return (
    <Switcher
      ariaLabel="Selecionar carteira"
      triggerLabel={"Carteira: " + (wallet()?.name ?? "nenhuma")}
      heading="Carteiras deste espaço"
      onOpenChange={() => setQuery("")}
      trigger={
        <>
          <Wallet class="size-4 shrink-0 text-ink" />
          <span class="truncate">{wallet()?.name ?? "Escolher carteira"}</span>
        </>
      }
      footer={(close) => (
        <Link
          to="/admin/wallets"
          search={search()}
          onClick={close}
          class={switcherLink}
        >
          <Wallet class="size-4" />
          Ver carteiras
        </Link>
      )}
    >
      {(close) => (
        <>
          <Show when={options().length > 4}>
            <SearchInput
              aria-label="Buscar carteira"
              placeholder="Buscar carteira"
              class="mb-1.5"
              value={query()}
              onInput={(e) => setQuery(e.currentTarget.value)}
            />
          </Show>
          <div class="max-h-64 overflow-y-auto">
            <For
              each={matches()}
              fallback={
                <p class="p-2.5 text-sm text-muted-foreground">
                  Nenhuma carteira encontrada.
                </p>
              }
            >
              {(item) => (
                <SwitcherOption
                  selected={item.id === wallet()?.id}
                  onSelect={() => {
                    close();
                    if (item.id !== wallet()?.id) void changeWallet(item.id);
                  }}
                >
                  <span class="truncate">{item.name}</span>
                  <Show when={item.sandbox}>
                    <Environment sandbox />
                  </Show>
                </SwitcherOption>
              )}
            </For>
          </div>
        </>
      )}
    </Switcher>
  );
}
