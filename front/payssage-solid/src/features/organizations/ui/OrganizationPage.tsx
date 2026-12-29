import { Link, useNavigate, useSearch } from "@tanstack/solid-router";
import type { Organization } from "@trieoh/payssage-api/schemas";
import { Avatar, buttonVariants, cn, EmptyState, Tabs } from "@trieoh/ui-solid";
import { createSignal, Match, Show, Switch, untrack } from "solid-js";
import ArrowLeft from "~icons/lucide/arrow-left";
import Receipt from "~icons/lucide/receipt-text";
import ScrollText from "~icons/lucide/scroll-text";
import Settings from "~icons/lucide/settings-2";
import Users from "~icons/lucide/users";
import Wallet from "~icons/lucide/wallet";
import { useConsoleWorkspace } from "@/features/admin/api/useConsoleWorkspace";
import { pageWidth } from "@/features/admin/shell/AdminPage";
import { PageBand } from "@/features/admin/shell/PageBand";
import { QueryState } from "@/features/admin/shell/QueryState";
import { AuditLog } from "@/features/audit/ui/AuditLog";
import { dateText } from "@/shared/lib/dates";
import { roles, type OrganizationTab } from "../model/organization";
import { OrganizationSettings } from "./OrganizationSettings";
import { Team } from "./Team";

const from = "/admin/organizations_/$organizationId";

function Details(props: { org: Organization }) {
  const { may, members, role } = useConsoleWorkspace();
  const id = untrack(() => props.org.id);
  const search = useSearch({ from });
  const navigate = useNavigate();
  const [emails, setEmails] = createSignal<Record<string, string>>({});
  const tab = (): OrganizationTab => {
    const wanted = search().tab;
    if (wanted === "audit") return may("admin") ? wanted : "team";
    return wanted === "settings" ? wanted : "team";
  };
  const people = () => members().data ?? [];
  return (
    <>
      <PageBand
        back={
          <Link
            to="/admin/organizations"
            search={{ org: id }}
            class="inline-flex items-center gap-1.5 text-xs font-medium text-muted-foreground transition-colors hover:text-foreground pointer-coarse:min-h-9"
          >
            <ArrowLeft class="size-3.5" aria-hidden="true" />
            Organizações
          </Link>
        }
        title={props.org.name}
        id={id}
        copyLabel="Copiar ID da organização"
        mark={
          <Avatar
            name={props.org.name}
            class="size-12 border-accent/20 bg-accent/12 font-heading text-base text-ink"
          />
        }
        art={{ id: id, sandbox: false }}
        actions={
          <>
            <Link
              to="/admin/wallets"
              search={{ org: id }}
              class={cn(buttonVariants({ variant: "outline" }), "bg-card")}
            >
              <Wallet class="size-4" />
              Carteiras
            </Link>
            <Link
              to="/admin/transactions"
              search={{ org: id, view: "all" }}
              class={cn(buttonVariants({ variant: "outline" }), "bg-card")}
            >
              <Receipt class="size-4" />
              Transações
            </Link>
          </>
        }
        tabs={
          <Tabs<OrganizationTab>
            ariaLabel="Partes da organização"
            items={[
              {
                id: "team",
                label: "Equipe",
                icon: Users,
                count: members().data?.length,
              },
              ...(may("admin")
                ? [
                    {
                      id: "audit" as const,
                      label: "Auditoria",
                      icon: ScrollText,
                    },
                  ]
                : []),
              { id: "settings", label: "Opções", icon: Settings },
            ]}
            value={tab()}
            onChange={(next) =>
              void navigate({
                to: ".",
                // Only the audit has filters, and it starts without any.
                search: { org: id, tab: next === "team" ? undefined : next },
                replace: true,
                resetScroll: false,
              })
            }
          />
        }
      >
        <span class="font-mono text-xs">@{props.org.slug}</span>
        <Show when={role()}>
          {(mine) => (
            <span>
              Você é{" "}
              <span class="font-medium text-foreground">
                {roles[mine()].toLowerCase()}
              </span>
            </span>
          )}
        </Show>
        <time datetime={props.org.created_at}>
          Criada em {dateText(props.org.created_at)}
        </time>
      </PageBand>
      <div class={pageWidth + " py-5 sm:py-6"}>
        <Switch
          fallback={
            <QueryState query={members()} noun="a equipe">
              <Team
                org={props.org}
                members={people()}
                emails={emails()}
                onFound={(member, email) =>
                  setEmails((all) => ({ ...all, [member.member_id]: email }))
                }
              />
            </QueryState>
          }
        >
          <Match when={tab() === "audit"}>
            <AuditLog source={{ kind: "organization", id }} />
          </Match>
          <Match when={tab() === "settings"}>
            <OrganizationSettings org={props.org} people={people().length} />
          </Match>
        </Switch>
      </div>
    </>
  );
}

export function OrganizationPage(props: { id: string }) {
  const { organizations, organization } = useConsoleWorkspace();
  return (
    <Show
      when={organization()?.id === props.id ? organization() : undefined}
      fallback={
        <div class={pageWidth + " py-6 sm:py-8"}>
          <QueryState query={organizations()} noun="a organização">
            <EmptyState
              glow={false}
              title="Organização não encontrada"
              description="Ela pode ter sido excluída, ou você não está mais na equipe."
              action={
                <Link
                  to="/admin/organizations"
                  search={{}}
                  class={buttonVariants({ variant: "outline" })}
                >
                  Ver organizações
                </Link>
              }
            />
          </QueryState>
        </div>
      }
    >
      {(org) => <Details org={org()} />}
    </Show>
  );
}
