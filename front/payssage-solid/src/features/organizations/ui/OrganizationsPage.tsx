import { useNavigate, useSearch } from "@tanstack/solid-router";
import { Button, EmptyState } from "@trieoh/ui-solid";
import { createMemo, createSignal, Show } from "solid-js";
import Building from "~icons/lucide/building-2";
import Plus from "~icons/lucide/plus";
import { useConsoleWorkspace } from "@/features/admin/api/useConsoleWorkspace";
import { AdminPage } from "@/features/admin/shell/AdminPage";
import { QueryState } from "@/features/admin/shell/QueryState";
import { useDeletedOrganizations } from "@/features/deletion/api";
import { ReceivedOffers } from "@/features/transfers/ui/ReceivedOffers";
import { CreateOrganization } from "./CreateOrganization";
import { Invitations } from "./Invitations";
import { OrganizationList } from "./OrganizationList";

export function OrganizationsPage() {
  const { organizations } = useConsoleWorkspace();
  const search = useSearch({ from: "/admin/organizations" });
  const navigate = useNavigate();
  const deleted = useDeletedOrganizations();
  const [creating, setCreating] = createSignal(false);
  const create = () => setCreating(true);
  // Apart from the queries, whose every change would make all the rows again.
  const all = createMemo(() => [
    ...(organizations().data ?? []),
    ...(deleted().data ?? []),
  ]);
  return (
    <AdminPage
      title="Organizações"
      count={organizations().data?.length}
      description="Carteiras cuidadas em equipe. Os convites que você receber aparecem aqui."
    >
      <Invitations />
      <ReceivedOffers kind="organization" />
      <QueryState
        query={organizations()}
        noun="as organizações"
        empty={!all().length}
        emptyState={
          <EmptyState
            glow={false}
            icon={<Building class="size-6 text-ink" />}
            title="Crie sua primeira organização"
            description="Gerencie carteiras em equipe e defina quem pode acessá-las."
            action={
              <Button onClick={create}>
                <Plus class="size-4" />
                Nova organização
              </Button>
            }
          />
        }
      >
        <OrganizationList
          items={all()}
          deleted={search().status === "deleted"}
          create={create}
        />
      </QueryState>
      <Show when={creating()}>
        <CreateOrganization
          close={() => setCreating(false)}
          onCreated={(id) => {
            setCreating(false);
            void navigate({
              to: "/admin/organizations/$organizationId",
              params: { organizationId: id },
              search: { org: id },
            });
          }}
        />
      </Show>
    </AdminPage>
  );
}
