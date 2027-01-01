import { Link } from "@tanstack/solid-router";
import { resolveStorageUrl } from "@trieoh/front-core/storage/url";
import { useAuth } from "@trieoh/identityx-sdk-ts-solid";
import { Avatar, Button, buttonVariants, cn, Popover } from "@trieoh/ui-solid";
import { For, Show } from "solid-js";
import ChevronDown from "~icons/lucide/chevron-down";
import LogOut from "~icons/lucide/log-out";
import Moon from "~icons/lucide/moon";
import Sun from "~icons/lucide/sun";
import { useAccountProfile } from "@/features/account/api/profile";
import { useLogout } from "@/features/auth/hooks/use-logout";
import { useConsoleWorkspace } from "../api/useConsoleWorkspace";
import { accountPages } from "../model/navigation";

const row = cn(
  buttonVariants({ variant: "ghost" }),
  "w-full justify-start gap-2.5 px-2.5 font-normal [&_svg]:size-4 [&_svg]:text-muted-foreground",
);

/** Who is signed in, and what belongs to them instead of to a wallet. */
export function AccountMenu(props: {
  light: boolean;
  /** Only shown on phones, which have no room for the button in the header. */
  toggleTheme: () => void;
}) {
  const { auth } = useAuth();
  const { search } = useConsoleWorkspace();
  const { busy, logout } = useLogout();
  const email = () => auth.profile()?.email || "Minha conta";
  const account = useAccountProfile();
  const mark = () => (
    <Avatar
      name={account.name() || email()}
      src={resolveStorageUrl(account.query().data?.pfp_url) || undefined}
      shape="pill"
      class="size-8 shrink-0 rounded-full border-accent/20 bg-accent/12 text-ink"
    />
  );
  return (
    <Popover
      ariaLabel="Conta"
      align="end"
      width={272}
      class="p-1.5"
      trigger={(trigger) => (
        <Button
          {...trigger}
          variant="ghost"
          aria-label="Menu da conta"
          title={email()}
          class="group h-10 shrink-0 gap-1 pr-2 pl-1 aria-expanded:bg-muted max-sm:pr-1"
        >
          {mark()}
          <ChevronDown class="size-3.5 shrink-0 text-muted-foreground transition-transform group-aria-expanded:rotate-180 max-sm:hidden" />
        </Button>
      )}
    >
      {(close) => (
        <>
          <div class="mb-1.5 flex items-center gap-2.5 border-b border-border px-2.5 pt-1.5 pb-3">
            {mark()}
            <div class="min-w-0 text-sm" title={email()}>
              <p class="truncate font-medium">{account.name() || email()}</p>
              <Show when={account.name()}>
                <p class="truncate text-xs text-muted-foreground">{email()}</p>
              </Show>
            </div>
          </div>
          <nav aria-label="Conta">
            <For each={accountPages}>
              {({ id, label, icon: Icon }) => (
                <Link
                  to={id}
                  search={search()}
                  onClick={close}
                  activeOptions={{ includeSearch: false }}
                  activeProps={{ class: "bg-accent/10 font-medium" }}
                  class={row}
                >
                  <Icon aria-hidden="true" />
                  {label}
                </Link>
              )}
            </For>
          </nav>
          <div class="mt-1.5 border-t border-border pt-1.5">
            <Button
              variant="ghost"
              class={cn(row, "sm:hidden")}
              onClick={() => props.toggleTheme()}
            >
              {props.light ? (
                <Moon aria-hidden="true" />
              ) : (
                <Sun aria-hidden="true" />
              )}
              {props.light ? "Usar tema escuro" : "Usar tema claro"}
            </Button>
            <Button
              variant="ghost"
              class={row}
              disabled={busy()}
              onClick={logout}
            >
              <LogOut aria-hidden="true" />
              Sair
            </Button>
          </div>
        </>
      )}
    </Popover>
  );
}
