import { useSearch } from "@tanstack/solid-router";
import { useAuth } from "@trieoh/identityx-sdk-ts-solid";
import type { AuditEntry } from "@trieoh/payssage-api/schemas";
import {
  Button,
  cn,
  EmptyState,
  PaginatedContainer,
  type SortField,
  type SortState,
} from "@trieoh/ui-solid";
import { createMemo, createSignal, For, Show, untrack } from "solid-js";
import ScrollText from "~icons/lucide/scroll-text";
import X from "~icons/lucide/x";
import { useConsoleWorkspace } from "@/features/admin/api/useConsoleWorkspace";
import { QueryState } from "@/features/admin/shell/QueryState";
import { readPeriod } from "@/features/transactions/model/period";
import { walletName } from "@/features/transactions/model/transactions";
import { PeriodFilter } from "@/features/transactions/ui/PeriodFilter";
import { shortId } from "@/shared/lib/text";
import { useChangeSearch } from "@/shared/lib/use-change-search";
import { ChoiceFilter } from "@/shared/ui/ChoiceFilter";
import { AUDIT_LIMIT, useAuditLog } from "../api";
import { Entry, wideColumns } from "./AuditEntry";
import {
  actionName,
  actionsOf,
  actorName,
  auditFilters,
  changesIn,
  type AuditSource,
} from "../model/audit";

export function AuditLog(props: { source: AuditSource }) {
  const { auth } = useAuth();
  const me = () => auth.profile()?.id;
  const { wallets } = useConsoleWorkspace();
  const walletOf = (entry: AuditEntry) => {
    if (props.source.kind === "wallet" || !entry.wallet_id) return undefined;
    return walletName(wallets().data, entry.wallet_id);
  };
  const search = useSearch({ strict: false });
  const change = useChangeSearch(search);
  const filters = createMemo(() => auditFilters(search()));
  const query = useAuditLog(
    untrack(() => props.source),
    filters,
  );
  const [text, setText] = createSignal("");
  const [sort, setSort] = createSignal<SortState<AuditEntry>>({
    field: "occurred_at",
    direction: "desc",
  });
  const byName = { ascLabel: "A → Z", descLabel: "Z → A" };
  const sortFields: SortField<AuditEntry>[] = [
    {
      key: "occurred_at",
      label: "Data",
      ascLabel: "Mais antigos",
      descLabel: "Mais recentes",
    },
    {
      key: "action",
      label: "Ação",
      ...byName,
      comparator: (a, b) =>
        actionName(a.action).localeCompare(actionName(b.action)),
    },
    {
      key: "actor_id",
      label: "Quem fez",
      ...byName,
      comparator: (a, b) =>
        actorName(a, me()).localeCompare(actorName(b, me())),
    },
  ];
  return (
    <section class="scroll-mt-20 space-y-3">
      <div class="flex flex-wrap items-center gap-2">
        <PeriodFilter period={readPeriod(search())} onChange={change} />
        <Show when={search().target}>
          {(target) => (
            <span class="inline-flex h-9 items-center gap-1 rounded-lg border border-accent/45 bg-accent/8 pr-1 pl-3 text-sm">
              Histórico de{" "}
              <span class="font-mono text-[13px]" title={target()}>
                {shortId(target())}
              </span>
              <Button
                size="icon"
                variant="ghost"
                class="size-7"
                aria-label="Voltar a ver tudo"
                onClick={() => change({ target: undefined })}
              >
                <X class="size-4" />
              </Button>
            </span>
          )}
        </Show>
      </div>
      <QueryState query={query()} noun="a auditoria">
        <PaginatedContainer<AuditEntry>
          layout="custom"
          pageSize={15}
          itemLabel="registros"
          items={query().data?.items ?? []}
          pageResetKey={JSON.stringify(filters())}
          filterPlaceholder="Buscar na auditoria"
          filterValue={text()}
          onFilterChange={setText}
          filterFields={[
            (entry) => actionName(entry.action),
            (entry) => actorName(entry, me()),
            (entry) =>
              changesIn(entry).map(({ name, was, is }) => [name, was, is]),
            (entry) => (entry.failed ? "Falhou" : ""),
            "claimed_user",
            "ip",
            "target_id",
            "actor_id",
          ]}
          headerActions={
            <ChoiceFilter
              class="max-sm:flex-1 sm:w-60"
              label="Ação"
              all="Todas as ações"
              searchable
              names={actionsOf(props.source.kind)}
              value={filters().action}
              onChange={(action) => change({ action })}
            />
          }
          sort={sort()}
          onSortChange={setSort}
          sortFields={sortFields}
          renderItems={(entries) => (
            <div
              aria-busy={query().isPlaceholderData ? "true" : "false"}
              class={cn(
                "@container overflow-hidden rounded-xl border border-border bg-card transition-opacity",
                query().isPlaceholderData && "opacity-55 delay-150",
              )}
            >
              <div
                aria-hidden="true"
                class={cn(
                  "hidden h-9 items-center gap-x-3 border-b border-border bg-foreground/3 px-4 text-xs font-medium text-muted-foreground @3xl:grid",
                  wideColumns,
                )}
              >
                <span class="col-start-2">Ação</span>
                <span>Quem fez</span>
                <span>O que mudou</span>
                <span class="text-right">Data</span>
              </div>
              <ul class="divide-y divide-border">
                <For each={entries}>
                  {(entry) => (
                    <Entry
                      entry={entry}
                      actorId={me()}
                      wallet={walletOf(entry)}
                      onTarget={
                        search().target
                          ? undefined
                          : (target) =>
                              change({
                                target,
                                action: undefined,
                                period: "all",
                              })
                      }
                    />
                  )}
                </For>
              </ul>
            </div>
          )}
          emptyState={
            <EmptyState
              glow={false}
              icon={<ScrollText class="size-6 text-ink" />}
              title="Nada encontrado"
              description="Tente outra busca, outro período ou todas as ações."
            />
          }
        />
        <Show when={query().data?.complete === false}>
          <p class="mt-2 text-xs text-muted-foreground">
            Aqui estão os {AUDIT_LIMIT.toLocaleString("pt-BR")} registros mais
            recentes. Para ver os mais antigos, escolha outras datas.
          </p>
        </Show>
      </QueryState>
    </section>
  );
}
