import { Link } from "@tanstack/solid-router";
import { useAuth } from "@trieoh/identityx-sdk-ts-solid";
import type { Organization } from "@trieoh/payssage-api/schemas";
import { Avatar, buttonVariants, cn, type TableColumn } from "@trieoh/ui-solid";
import { createSignal, Show, untrack } from "solid-js";
import ArrowRight from "~icons/lucide/arrow-right";
import { erasedAt } from "@/features/deletion/model/deletion";
import { RestoreButton } from "@/features/deletion/ui/RestoreButton";
import { dateText } from "@/shared/lib/dates";
import { RecordList } from "@/shared/ui/RecordList";
import { StatusText } from "@/shared/ui/StatusText";
import { rowCover } from "@/shared/ui/row-cover";

const Name = (props: { org: Organization }) => {
  const name = () => (
    <>
      <span class="block max-w-72 truncate font-medium" title={props.org.name}>
        {props.org.name}
      </span>
      <span class="block max-w-72 truncate font-mono text-xs font-normal text-muted-foreground">
        @{props.org.slug}
      </span>
    </>
  );
  return (
    <div class="flex min-w-0 items-center gap-3 py-1.5">
      <Avatar
        name={props.org.name}
        class={cn(
          "size-9 border-accent/20 bg-accent/12 font-heading text-xs text-ink",
          props.org.deleted_at && "opacity-50 grayscale",
        )}
      />
      <Show
        when={!props.org.deleted_at}
        fallback={<div class="min-w-0 text-muted-foreground">{name()}</div>}
      >
        <Link
          to="/admin/organizations/$organizationId"
          params={{ organizationId: props.org.id }}
          search={{ org: props.org.id }}
          class={`min-w-0 ${rowCover}`}
        >
          {name()}
        </Link>
      </Show>
    </div>
  );
};

const Status = (props: { org: Organization }) => (
  <Show
    when={props.org.deleted_at}
    fallback={<StatusText tone="good">Ativa</StatusText>}
  >
    {(at) => (
      <StatusText tone="off" class="text-muted-foreground">
        Excluída, apagada em {dateText(erasedAt(at()))}
      </StatusText>
    )}
  </Show>
);

/** The ones the person is in, and the ones that can still come back. */
export function OrganizationList(props: {
  items: Organization[];
  /** Set by who comes only for the deleted ones. */
  deleted?: boolean;
  create: () => void;
}) {
  const { auth } = useAuth();
  const [status, setStatus] = createSignal<"active" | "deleted" | undefined>(
    untrack(() => (props.deleted ? "deleted" : undefined)),
  );
  const columns: TableColumn<Organization>[] = [
    { id: "name", header: "Organização", cell: (org) => <Name org={org} /> },
    {
      id: "owner",
      header: "Proprietário",
      cell: (org) =>
        org.owner_id === auth.profile()?.id ? "Você" : "Outra pessoa",
    },
    {
      id: "created",
      header: "Criada em",
      class: "tabular-nums",
      cell: (org) => dateText(org.created_at),
    },
    {
      id: "status",
      header: "Status",
      class: "tabular-nums",
      cell: (org) => <Status org={org} />,
    },
    {
      id: "actions",
      header: <span class="sr-only">Ações</span>,
      align: "right",
      cell: (org) => (
        <Show
          when={!org.deleted_at}
          fallback={<RestoreButton kind="organization" item={org} />}
        >
          <Link
            to="/admin/wallets"
            search={{ org: org.id }}
            aria-label={`Carteiras de ${org.name}`}
            class={cn(
              buttonVariants({ variant: "ghost", size: "sm" }),
              "relative z-1 -mr-2",
            )}
          >
            Carteiras
            <ArrowRight class="size-3.5" aria-hidden="true" />
          </Link>
        </Show>
      ),
    },
  ];
  return (
    <RecordList
      noun="organizações"
      items={props.items}
      columns={columns}
      createAction={{ label: "Nova organização", onClick: props.create }}
      statuses={{ active: "Ativas", deleted: "Excluídas" }}
      statusOf={(org) => (org.deleted_at ? "deleted" : "active")}
      status={status()}
      onStatusChange={setStatus}
      filterFields={["name", "slug", "id"]}
      defaultSort={{ field: "name", direction: "asc" }}
      sortFields={[
        {
          key: "name",
          label: "Nome",
          ascLabel: "A a Z",
          descLabel: "Z a A",
        },
        {
          key: "created_at",
          label: "Criação",
          ascLabel: "Mais antigas",
          descLabel: "Mais recentes",
        },
      ]}
    />
  );
}
