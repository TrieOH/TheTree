import { Link } from "@tanstack/solid-router";
import { Avatar, Button } from "@trieoh/ui-solid";
import { For, Show } from "solid-js";
import User from "~icons/lucide/user-round";
import Building from "~icons/lucide/building-2";
import Users from "~icons/lucide/users";
import { useConsoleWorkspace } from "../api/useConsoleWorkspace";
import { Switcher, SwitcherOption, switcherLink } from "./Switcher";

function WorkspaceMark(props: { name: string; personal: boolean }) {
  return (
    <Show
      when={!props.personal}
      fallback={
        <span class="grid size-6 shrink-0 place-items-center rounded-md bg-muted text-muted-foreground">
          <User class="size-3.5" />
        </span>
      }
    >
      <Avatar
        name={props.name}
        size="sm"
        class="size-6 border-accent/20 bg-accent/12 text-[9px] text-ink"
      />
    </Show>
  );
}

export function OrganizationSwitcher(props: {
  /** Leaves only the mark on phones, where the wallet needs the space. */
  compact: boolean;
}) {
  const { search, organization, organizations, changeOrganization } =
    useConsoleWorkspace();
  const current = () =>
    search().org ? (organization()?.name ?? "Organização") : "Conta pessoal";
  return (
    <Switcher
      ariaLabel="Selecionar organização"
      triggerLabel={"Organização: " + current()}
      heading="Conta ou organização"
      triggerClass={props.compact ? "max-sm:shrink-0" : undefined}
      trigger={
        <>
          <WorkspaceMark name={current()} personal={!search().org} />
          <span class={props.compact ? "truncate max-sm:hidden" : "truncate"}>
            {current()}
          </span>
        </>
      }
      footer={(close) => (
        <>
          <Show when={organization()}>
            {(org) => (
              <Link
                to="/admin/organizations/$organizationId"
                params={{ organizationId: org().id }}
                search={{ org: org().id }}
                onClick={close}
                class={switcherLink}
              >
                <Users class="size-4" />
                Equipe e opções
              </Link>
            )}
          </Show>
          <Link
            to="/admin/organizations"
            search={{ org: search().org }}
            onClick={close}
            class={switcherLink}
          >
            <Building class="size-4" />
            Todas as organizações
          </Link>
        </>
      )}
    >
      {(close) => (
        <div class="max-h-64 overflow-y-auto">
          <Show when={organizations().isError}>
            <div class="mx-2 mb-1 space-y-2 rounded-md border border-border bg-muted/40 p-2">
              <p role="alert" class="text-sm text-muted-foreground">
                Não foi possível carregar as organizações.
              </p>
              <Button
                size="sm"
                variant="outline"
                disabled={organizations().isFetching}
                onClick={() => void organizations().refetch()}
              >
                Tentar novamente
              </Button>
            </div>
          </Show>
          <For
            each={[
              { id: "", name: "Conta pessoal" },
              ...(organizations().data ?? []),
            ]}
          >
            {(org) => (
              <SwitcherOption
                selected={org.id === (search().org ?? "")}
                onSelect={() => {
                  close();
                  void changeOrganization(org.id);
                }}
              >
                <WorkspaceMark name={org.name} personal={!org.id} />
                <span class="truncate">{org.name}</span>
              </SwitcherOption>
            )}
          </For>
        </div>
      )}
    </Switcher>
  );
}
