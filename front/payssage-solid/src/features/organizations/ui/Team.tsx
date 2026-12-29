import { useAuth } from "@trieoh/identityx-sdk-ts-solid";
import { useQuery } from "@trieoh/front-core-solid";
import {
  Badge,
  Button,
  cn,
  CopyButton,
  type TableColumn,
} from "@trieoh/ui-solid";
import type {
  Invitation,
  Organization,
  OrganizationMember,
  OrganizationRole,
} from "@trieoh/payssage-api/schemas";
import { createMemo, createSignal, Show, untrack } from "solid-js";
import Shield from "~icons/lucide/shield-check";
import UserMinus from "~icons/lucide/user-minus";
import { useConsoleWorkspace } from "@/features/admin/api/useConsoleWorkspace";
import { dateText } from "@/shared/lib/dates";
import { RecordList } from "@/shared/ui/RecordList";
import { RowMenu } from "@/shared/ui/RowMenu";
import { StatusText } from "@/shared/ui/StatusText";
import { act, ask } from "@/shared/lib/act";
import { openInvitationsQuery, useRevokeInvitation } from "../api";
import {
  canChangeMember,
  roles,
  teamRows,
  type TeamRow,
} from "../model/organization";
import { usePeople } from "../api/people";
import { personName } from "../model/people";
import { InviteDialog } from "./InviteDialog";
import { NamesMissing } from "./NamesMissing";
import { PersonPhoto } from "./PersonPhoto";
import { RemoveDialog, RoleDialog } from "./MemberDialogs";

const Someone = (props: { row: TeamRow; me: boolean }) => (
  <div class="flex min-w-0 items-center gap-3 py-1">
    <PersonPhoto person={props.row} />
    <div class="min-w-0 max-w-72">
      <p
        class={cn(
          "truncate",
          props.row.name || props.row.email
            ? "font-medium"
            : "font-mono text-[13px]",
        )}
        title={props.row.id}
      >
        {personName(props.row)}
      </p>
      <Show when={props.row.name && props.row.email}>
        {(email) => (
          <p class="truncate text-xs text-muted-foreground" title={email()}>
            {email()}
          </p>
        )}
      </Show>
    </div>
    <Show when={props.me}>
      <Badge variant="outline" shape="soft">
        você
      </Badge>
    </Show>
    <Show when={props.row.member}>
      <CopyButton size="sm" text={props.row.id} label="Copiar ID do membro" />
    </Show>
  </div>
);

export function Team(props: {
  org: Organization;
  members: OrganizationMember[];
}) {
  const { auth } = useAuth();
  const { may } = useConsoleWorkspace();
  const org = untrack(() => props.org.id);
  const me = () => auth.profile()?.id;
  const invitations = useQuery(() => ({
    ...openInvitationsQuery(org),
    enabled: may("admin"),
  }));
  const revoke = useRevokeInvitation(org);
  const team = usePeople(() => org);
  const [role, setRole] = createSignal<OrganizationRole | "invited">();
  const [inviting, setInviting] = createSignal(false);
  const [asking, setAsking] = createSignal<{
    what: "role" | "remove";
    member: OrganizationMember;
    name: string;
    email?: string;
  }>();
  const rows = createMemo(() =>
    teamRows(
      props.members,
      invitations().data ?? [],
      // The person's own e-mail is known without asking for the others.
      team
        .people()
        .map((person) =>
          person.id === me()
            ? { ...person, email: auth.profile()?.email || person.email }
            : person,
        ),
    ),
  );
  const mayChange = (member: OrganizationMember) =>
    canChangeMember(member, {
      id: me(),
      owner: may("owner"),
      admin: may("admin"),
    });
  const cancel = (invitation: Invitation) =>
    act(
      ask(
        () => revoke.mutateAsync(invitation.id),
        "Não foi possível cancelar. Tente de novo.",
      ),
      { done: "Convite cancelado. O link não funciona mais." },
    );
  const Actions = (row: TeamRow) => {
    const { member, invitation, email } = row;
    const name = personName(row);
    if (invitation)
      return (
        <Button
          size="sm"
          variant="ghost"
          class="text-muted-foreground"
          aria-label={`Cancelar o convite de ${invitation.email}`}
          disabled={revoke.result().isPending}
          onClick={() => void cancel(invitation)}
        >
          Cancelar
        </Button>
      );
    return (
      <Show when={mayChange(member)}>
        <RowMenu
          label={`Ações de ${name}`}
          items={[
            {
              id: "role",
              label: "Mudar permissão",
              icon: <Shield />,
              onSelect: () => setAsking({ what: "role", member, name, email }),
            },
            { id: "line", separator: true },
            {
              id: "remove",
              label: "Remover da equipe",
              icon: <UserMinus />,
              destructive: true,
              onSelect: () =>
                setAsking({ what: "remove", member, name, email }),
            },
          ]}
        />
      </Show>
    );
  };
  const columns: TableColumn<TeamRow>[] = [
    {
      id: "person",
      header: "Pessoa",
      cell: (row) => <Someone row={row} me={row.id === me()} />,
    },
    { id: "role", header: "Permissão", cell: (row) => roles[row.role] },
    {
      id: "since",
      header: "Situação",
      class: "tabular-nums",
      cell: (row) =>
        row.invitation ? (
          <StatusText tone="moving">
            Convite vale até {dateText(row.invitation.expires_at)}
          </StatusText>
        ) : (
          <StatusText tone="good">
            Na equipe desde {dateText(row.since)}
          </StatusText>
        ),
    },
    {
      id: "actions",
      header: <span class="sr-only">Ações</span>,
      align: "right",
      cell: Actions,
    },
  ];
  return (
    <>
      <NamesMissing team={team} class="mb-3" />
      <RecordList
        noun="pessoas"
        placeholder="Buscar por nome, e-mail ou ID"
        items={rows()}
        columns={columns}
        createAction={
          may("admin")
            ? {
                label: "Convidar por e-mail",
                onClick: () => setInviting(true),
              }
            : undefined
        }
        filterLabel="Permissão"
        everyStatus="Toda a equipe"
        statuses={{ ...roles, invited: "Convites enviados" }}
        statusOf={(row) => (row.invitation ? "invited" : row.role)}
        status={role()}
        onStatusChange={setRole}
        filterFields={["name", "email", "id"]}
        empty={() => "Ninguém encontrado."}
        defaultSort={{ field: "since", direction: "asc" }}
        sortFields={[
          {
            key: "since",
            label: "Entrada",
            ascLabel: "Mais antigas",
            descLabel: "Mais recentes",
          },
          {
            key: "name",
            label: "Nome",
            comparator: (a, b) => personName(a).localeCompare(personName(b)),
            ascLabel: "A a Z",
            descLabel: "Z a A",
          },
        ]}
      />
      <Show when={inviting()}>
        <InviteDialog org={props.org} close={() => setInviting(false)} />
      </Show>
      <Show when={asking()} keyed>
        {({ what, member, name, email }) => {
          const common = {
            member,
            name,
            close: () => setAsking(undefined),
          };
          return what === "role" ? (
            <RoleDialog {...common} />
          ) : (
            <RemoveDialog {...common} email={email} />
          );
        }}
      </Show>
    </>
  );
}
