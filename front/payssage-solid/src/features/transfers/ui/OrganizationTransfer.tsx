import type { Organization } from "@trieoh/payssage-api/schemas";
import { InputLabel } from "@trieoh/ui-solid";
import { createSignal, Show, untrack } from "solid-js";
import ArrowRightLeft from "~icons/lucide/arrow-right-left";
import { accessInput } from "@/features/admin/shell/AccessFields";
import { FormDialog } from "@/features/admin/shell/FormDialog";
import { useFindMember } from "@/features/organizations/api";
import { findProblem } from "@/features/organizations/model/organization";
import { act, ask } from "@/shared/lib/act";
import { useOfferOrganization, useOpenTransfers } from "../api";
import { offerProblems } from "../model/transfer";
import { OfferRow } from "./OfferRow";
import { Effect } from "effect";

function TransferDialog(props: { org: Organization; close: () => void }) {
  const org = untrack(() => props.org);
  const find = useFindMember(org.id);
  const offer = useOfferOrganization(org.id);
  const pending = () => find.result().isPending || offer.result().isPending;
  const [email, setEmail] = createSignal("");
  const [error, setError] = createSignal("");
  async function submit() {
    setError("");
    await act(
      Effect.gen(function* () {
        const person = yield* ask(
          () => find.mutateAsync(email().trim()),
          findProblem,
        );
        yield* ask(
          () => offer.mutateAsync(person.member_id),
          "Não foi possível transferir. Tente de novo.",
          offerProblems,
        );
      }),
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
      disabled={!email().trim()}
      close={props.close}
      onSubmit={(form) => {
        if (form.reportValidity()) void submit();
      }}
    >
      <InputLabel
        {...accessInput}
        label="E-mail de quem vai receber"
        type="email"
        required
        autocomplete="off"
        value={email()}
        disabled={pending()}
        error={error() || undefined}
        hint="A pessoa precisa já estar na equipe."
        onInput={(event) => {
          setEmail(event.currentTarget.value);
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
