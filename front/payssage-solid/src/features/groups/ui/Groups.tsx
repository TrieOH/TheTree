import { Link, useNavigate, useSearch } from "@tanstack/solid-router";
import type { Group, Wallet } from "@trieoh/payssage-api/schemas";
import {
  Button,
  buttonVariants,
  CopyButton,
  EmptyState,
} from "@trieoh/ui-solid";
import { createSignal, Show } from "solid-js";
import Folder from "~icons/lucide/folder";
import FolderOpen from "~icons/lucide/folder-open";
import Folders from "~icons/lucide/folders";
import Pencil from "~icons/lucide/pencil";
import Plus from "~icons/lucide/plus";
import { useConsoleWorkspace } from "@/features/admin/api/useConsoleWorkspace";
import {
  PickEntry,
  PickList,
  pickLink,
} from "@/features/admin/shell/PickList";
import { QueryState } from "@/features/admin/shell/QueryState";
import { dateText } from "@/shared/lib/dates";
import { SectionHeader } from "@/shared/ui/SectionHeader";
import { useGroups } from "../api";
import { GroupDialog } from "./GroupDialog";
import { GroupTotals } from "./GroupTotals";

function GroupLink(props: { id: string; name: string; open: boolean }) {
  const { search } = useConsoleWorkspace();
  return (
    <Link
      to="/admin/groups"
      search={{ ...search(), group: props.id }}
      aria-current={props.open ? "true" : undefined}
      resetScroll={false}
      class={pickLink(props.open)}
    >
      <PickEntry
        icon={props.open ? FolderOpen : Folder}
        name={props.name}
        open={props.open}
      >
        <Show when={props.name !== props.id} fallback="Sem nome">
          <span class="truncate font-mono" title={props.id}>
            {props.id}
          </span>
        </Show>
      </PickEntry>
    </Link>
  );
}

export function Groups(props: { wallet: Wallet }) {
  const { may, search } = useConsoleWorkspace();
  const url = useSearch({ from: "/admin/groups" });
  const navigate = useNavigate({ from: "/admin/groups" });
  const query = useGroups(props.wallet);
  const [editing, setEditing] = createSignal<{ group?: Group }>();
  const create = () => setEditing({});
  const groups = () =>
    (query().data ?? []).map((group) => ({
      id: group.id,
      name: group.label || group.id,
      group,
    }));
  const opened = () =>
    groups().find((item) => item.id === url().group) ?? groups()[0];
  return (
    <>
      <QueryState
        query={query()}
        noun="os grupos"
        empty={!groups().length}
        emptyState={
          <EmptyState
            glow={false}
            icon={<Folders class="size-6 text-ink" />}
            title="Nenhum grupo nesta carteira"
            description="Junte os pagamentos de um evento ou de uma campanha e veja o total de cada um. O grupo também nasce sozinho quando um pagamento chega com ele."
            action={
              <Show when={may("admin")}>
                <Button onClick={create}>
                  <Plus class="size-4" />
                  Novo grupo
                </Button>
              </Show>
            }
          />
        }
      >
        <PickList
          items={groups()}
          noun="grupos"
          createAction={
            may("admin") ? { label: "Novo grupo", onClick: create } : undefined
          }
          item={(item) => (
            <GroupLink
              id={item.id}
              name={item.name}
              open={item.id === opened()?.id}
            />
          )}
        >
          <Show when={opened()?.id} keyed>
            {(id) => (
              <section>
                <SectionHeader
                  title={opened()?.name ?? id}
                  description={`Desde ${dateText(opened()?.group.created_at ?? "")}`}
                >
                  <div class="flex flex-wrap items-center gap-2">
                    <CopyButton text={id} label="Copiar ID do grupo" />
                    <Show when={may("admin")}>
                      <Button
                        size="sm"
                        variant="ghost"
                        onClick={() => setEditing({ group: opened()?.group })}
                      >
                        <Pencil class="size-4" />
                        Renomear
                      </Button>
                    </Show>
                    <Link
                      to="/admin/transactions"
                      search={{ ...search(), group: id, period: "all" }}
                      class={buttonVariants({ variant: "outline", size: "sm" })}
                    >
                      Ver transações
                    </Link>
                  </div>
                </SectionHeader>
                <GroupTotals wallet={props.wallet} id={id} />
              </section>
            )}
          </Show>
        </PickList>
      </QueryState>
      <Show when={editing()} keyed>
        {(edit) => (
          <GroupDialog
            wallet={props.wallet}
            group={edit.group}
            taken={groups().map((item) => item.id)}
            close={() => setEditing(undefined)}
            onSaved={(group) => {
              setEditing(undefined);
              void navigate({
                to: ".",
                search: { ...url(), group },
                replace: true,
                resetScroll: false,
              });
            }}
          />
        )}
      </Show>
    </>
  );
}
