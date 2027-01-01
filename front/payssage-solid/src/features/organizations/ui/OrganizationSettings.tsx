import { useNavigate } from "@tanstack/solid-router";
import type { Organization } from "@trieoh/payssage-api/schemas";
import { AlertModal, Button } from "@trieoh/ui-solid";
import { createSignal, Show, untrack } from "solid-js";
import LogOut from "~icons/lucide/log-out";
import { useConsoleWorkspace } from "@/features/admin/api/useConsoleWorkspace";
import { SettingRow } from "@/features/admin/shell/SettingRow";
import { DeleteRow } from "@/features/deletion/ui/DeleteRow";
import { OrganizationTransfer } from "@/features/transfers/ui/OrganizationTransfer";
import { act, ask } from "@/shared/lib/act";
import { useLeaveOrganization } from "../api";

function LeaveRow(props: { org: Organization; onLeft: () => void }) {
  const leave = useLeaveOrganization(untrack(() => props.org.id));
  const [open, setOpen] = createSignal(false);
  const confirm = () =>
    act(
      ask(() => leave.mutateAsync(), "Não foi possível sair. Tente de novo."),
      { done: `Você saiu de ${props.org.name}.`, after: props.onLeft },
    );
  return (
    <>
      <SettingRow
        icon={<LogOut />}
        title="Sair da organização"
        description="Você perde o acesso às carteiras dela. Para voltar, só com outro convite."
      >
        <Button variant="outline" onClick={() => setOpen(true)}>
          Sair…
        </Button>
      </SettingRow>
      <AlertModal
        open={open()}
        onOpenChange={setOpen}
        variant="destructive"
        title={`Sair de ${props.org.name}?`}
        description="O acesso acaba na hora, e os convites que você enviou são cancelados."
        confirmLabel="Sair"
        cancelLabel="Voltar"
        loading={leave.result().isPending}
        onConfirm={confirm}
      />
    </>
  );
}

/** What can be done to the organization itself, by who may do it. */
export function OrganizationSettings(props: {
  org: Organization;
  /** How many people are in it. */
  people: number;
}) {
  const navigate = useNavigate();
  const { may } = useConsoleWorkspace();
  const goBack = () =>
    void navigate({ to: "/admin/organizations", search: {} });
  return (
    <div class="grid gap-3">
      <Show
        when={may("owner")}
        fallback={<LeaveRow org={props.org} onLeft={goBack} />}
      >
        <OrganizationTransfer org={props.org} possible={props.people > 1} />
        <DeleteRow kind="organization" item={props.org} onDeleted={goBack} />
      </Show>
    </div>
  );
}
