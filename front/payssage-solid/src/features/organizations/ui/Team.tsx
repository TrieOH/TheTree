import { useAuth } from "@trieoh/identityx-sdk-ts-solid";
import { useQuery } from "@trieoh/front-core-solid";
import {
  Avatar,
  Badge,
  Button,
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
import User from "~icons/lucide/user-round";
import UserMinus from "~icons/lucide/user-minus";
import { useConsoleWorkspace } from "@/features/admin/api/useConsoleWorkspace";
import { dateText } from "@/shared/lib/dates";
import { RecordList } from "@/shared/ui/RecordList";
import { RowMenu } from "@/shared/ui/RowMenu";
import { StatusText } from "@/shared/ui/StatusText";
import { act, ask } from "@/shared/lib/act";
import { shortId } from "@/shared/lib/text";
import {
  openInvitationsQuery,
  useFindMember,
  useRevokeInvitation,
} from "../api";
import {
  canChangeMember,
  findProblem,
  roles,
  teamRows,
  type TeamRow,
} from "../model/organization";
import { InviteDialog } from "./InviteDialog";
import { RemoveDialog, RoleDialog } from "./MemberDialogs";

/** Payssage only knows IDs, so an e-mail is there for the ones someone looked for. */
const Person = (props: { row: TeamRow; me: boolean }) => (
  <div class="flex min-w-0 items-center gap-3 py-1">
    <Show
      when={props.row.email}
      fallback={
        <span
          aria-hidden="true"
          class="grid size-8 shrink-0 place-items-center rounded-full bg-muted text-muted-foreground"
        >
          <User class="size-4" />
        </span>
      }
    >
      {(email) => (
        <Avatar
          name={email()}
          shape="pill"
          class="size-8 border-accent/20 bg-accent/12 text-xs text-ink"
        />
      )}
    </Show>
    <span
      class={
        props.row.email
          ? "max-w-72 truncate font-medium"
          : "truncate font-mono text-[13px]"
      }
      title={props.row.email ?? props.row.id}
    >
      {props.row.email ?? shortId(props.row.id)}
    </span>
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

/** Asks which of the IDs of the team is the person who uses an e-mail. */
function LookUp(props: {
  org: string;
  email: string;
  onFound: (member: OrganizationMember, email: string) => void;
}) {
  const find = useFindMember(untrack(() => props.org));
  const [error, setError] = createSignal("");
  function run() {
    const email = props.email.trim();
    return act(
      ask(() => find.mutateAsync(email), findProblem),
      {
        after: (member) => props.onFound(member, email),
        onProblem: setError,
      },
    );
  }
  return (
    <div class="grid justify-items-center gap-3">
      <p>
        {error() ||
          "O Payssage só guarda o ID das pessoas. Veja qual deles usa este e-mail."}
      </p>
      <Show when={!error()}>
        <Button
          variant="outline"
          disabled={find.result().isPending}
          onClick={() => void run()}
        >
          {find.result().isPending ? "Procurando…" : `Procurar ${props.email}`}
        </Button>
      </Show>
    </div>
  );
}

export function Team(props: {
  org: Organization;
  members: OrganizationMember[];
  /** The e-mails looked for while the page is open, by the ID they are of. */
  emails: Readonly<Record<string, string>>;
  onFound: (member: OrganizationMember, email: string) => void;
}) {
  const { auth } = useAuth();
  const { may } = useConsoleWorkspace();
  const org = untrack(() => props.org.id);
  const me = () => auth.profile()?.id;
  const invitations = useQuery(() => ({
    ...openInvitationsQuery(me(), org),
    enabled: may("admin"),
  }));
  const revoke = useRevokeInvitation(org);
  const [role, setRole] = createSignal<OrganizationRole | "invited">();
  const [inviting, setInviting] = createSignal(false);
  const [asking, setAsking] = createSignal<{
    what: "role" | "remove";
    member: OrganizationMember;
    email?: string;
  }>();
  const rows = createMemo(() => {
    const id = me();
    return teamRows(props.members, invitations().data ?? [], {
      ...props.emails,
      ...(id && { [id]: auth.profile()?.email || "Sua conta" }),
    });
  });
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
  const Actions = ({ member, invitation, email }: TeamRow) => {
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
          label={`Ações de ${email ?? shortId(member.member_id)}`}
          items={[
            {
              id: "role",
              label: "Mudar permissão",
              icon: <Shield />,
              onSelect: () => setAsking({ what: "role", member, email }),
            },
            { id: "line", separator: true },
            {
              id: "remove",
              label: "Remover da equipe",
              icon: <UserMinus />,
              destructive: true,
              onSelect: () => setAsking({ what: "remove", member, email }),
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
      cell: (row) => <Person row={row} me={row.id === me()} />,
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
      <RecordList
        noun="pessoas"
        placeholder="Buscar por e-mail ou ID"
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
        filterFields={["email", "id"]}
        empty={(text) =>
          text.includes("@") ? (
            <LookUp
              org={org}
              email={text}
              onFound={(member, email) => {
                setRole(undefined);
                props.onFound(member, email);
              }}
            />
          ) : (
            "Ninguém encontrado. Para saber de quem é um ID, busque pelo e-mail completo."
          )
        }
        defaultSort={{ field: "since", direction: "asc" }}
        sortFields={[
          {
            key: "since",
            label: "Entrada",
            ascLabel: "Mais antigas",
            descLabel: "Mais recentes",
          },
          {
            key: "email",
            label: "E-mail",
            ascLabel: "A a Z",
            descLabel: "Z a A",
          },
        ]}
      />
      <Show when={inviting()}>
        <InviteDialog org={props.org} close={() => setInviting(false)} />
      </Show>
      <Show when={asking()} keyed>
        {({ what, member, email }) => {
          const common = {
            member,
            name: email ?? shortId(member.member_id),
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
