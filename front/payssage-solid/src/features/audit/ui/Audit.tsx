import { useNavigate, useSearch } from "@tanstack/solid-router";
import { Tabs } from "@trieoh/ui-solid";
import { Match, Show, Switch } from "solid-js";
import { useConsoleWorkspace } from "@/features/admin/api/useConsoleWorkspace";
import { AdminPage } from "@/features/admin/shell/AdminPage";
import { CurrentWallet } from "@/features/admin/shell/WalletPage";
import { AuditLog } from "./AuditLog";

/** What was done in the wallet, in its organization, or by the person anywhere. */
export function Audit() {
  const { search: workspace, organization, may } = useConsoleWorkspace();
  const search = useSearch({ from: "/admin/audit" });
  const navigate = useNavigate({ from: "/admin/audit" });
  const wide = () => Boolean(organization()) && may("admin");
  const view = () => {
    const wanted = search().view;
    if (wanted === "me") return wanted;
    return wanted === "organization" && wide() ? wanted : "wallet";
  };
  const views = () => [
    { id: "wallet" as const, label: "Esta carteira" },
    ...(wide()
      ? [{ id: "organization" as const, label: "Toda a organização" }]
      : []),
    { id: "me" as const, label: "O que eu fiz" },
  ];
  return (
    <AdminPage
      title="Auditoria"
      description="Quem fez o quê. O que é importante fica guardado por 5 anos e o resto por 6 meses."
      tabs={
        <Tabs
          ariaLabel="De onde ver a auditoria"
          items={views()}
          value={view()}
          onChange={(next) =>
            void navigate({
              to: ".",
              // What was filtered in one may not be in the other.
              search: {
                ...workspace(),
                view: next === "wallet" ? undefined : next,
                period: search().period,
                from: search().from,
                to: search().to,
              },
              replace: true,
              resetScroll: false,
            })
          }
        />
      }
    >
      <Switch
        fallback={
          <CurrentWallet>
            {(wallet) => <AuditLog source={{ kind: "wallet", id: wallet.id }} />}
          </CurrentWallet>
        }
      >
        <Match when={view() === "me"}>
          <AuditLog source={{ kind: "me", id: "me" }} />
        </Match>
        <Match when={view() === "organization"}>
          <Show when={organization()?.id} keyed>
            {(id) => <AuditLog source={{ kind: "organization", id }} />}
          </Show>
        </Match>
      </Switch>
    </AdminPage>
  );
}
