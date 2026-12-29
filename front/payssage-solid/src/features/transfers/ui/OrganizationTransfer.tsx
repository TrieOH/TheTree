import type { Organization } from "@trieoh/payssage-api/schemas";
import { createSignal, Show, untrack } from "solid-js";
import ArrowRightLeft from "~icons/lucide/arrow-right-left";
import { FormDialog } from "@/features/admin/shell/FormDialog";
import { PersonSelect } from "@/features/organizations/ui/PersonSelect";
import { act, ask } from "@/shared/lib/act";
import { useOfferOrganization, useOpenTransfers } from "../api";
import { OfferRow } from "./OfferRow";

function TransferDialog(props: { org: Organization; close: () => void }) {
  const org = untrack(() => props.org);
  const offer = useOfferOrganization(org.id);
  const pending = () => offer.result().isPending;
  const [person, setPerson] = createSignal("");
  const [error, setError] = createSignal("");
  async function submit() {
    setError("");
    await act(
      ask(
        () => offer.mutateAsync(person()),
        "Não foi possível transferir. Tente de novo.",
      ),
      {
        done: "Oferta enviada. Ela vale por 7 dias.",
        after: props.close,
        onProblem: setError,
      },
    );
  }
  return (
    <FormDialog
      title="Transferir organização"
      description={org.name}
      icon={<ArrowRightLeft />}
      submitLabel="Enviar oferta"
      pendingLabel="Enviando…"
      pending={pending()}
      error={error()}
      disabled={!person()}
      close={props.close}
      onSubmit={() => void submit()}
    >
      <PersonSelect
        org={org.id}
        caption="Quem vai receber"
        value={person()}
        disabled={pending()}
        onChange={(id) => {
          setPerson(id);
          setError("");
        }}
      />
      <ul class="list-disc space-y-1.5 pl-5 text-muted-foreground">
        <li>As carteiras da organização passam a ser dessa pessoa.</li>
        <li>Você continua na equipe, como administrador.</li>
        <li>
          Nada muda até ela aceitar. A oferta vale por 7 dias, e você pode
          retirar antes.
        </li>
      </ul>
    </FormDialog>
  );
}

export function OrganizationTransfer(props: {
  org: Organization;
  /** There is someone else to give it to. */
  possible: boolean;
}) {
  const [open, setOpen] = createSignal(false);
  const transfers = useOpenTransfers();
  return (
    <>
      <OfferRow
        title="Transferir organização"
        description={
          props.possible
            ? "Outra pessoa da equipe passa a ser a proprietária."
            : "Convide alguém para a equipe antes de transferir."
        }
        offer={transfers().data?.find(
          (item) => item.organization_id === props.org.id,
        )}
        disabled={!props.possible || transfers().isPending}
        onOffer={() => setOpen(true)}
      />
      <Show when={open()}>
        <TransferDialog org={props.org} close={() => setOpen(false)} />
      </Show>
    </>
  );
}
