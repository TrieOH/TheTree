import { useNavigate } from "@tanstack/solid-router";
import type { Wallet } from "@trieoh/payssage-api/schemas";
import { useAuth } from "@trieoh/identityx-sdk-ts-solid";
import { InputLabel, toast } from "@trieoh/ui-solid";
import { createSignal, Show, untrack } from "solid-js";
import ArrowRightLeft from "~icons/lucide/arrow-right-left";
import { useConsoleWorkspace } from "@/features/admin/api/useConsoleWorkspace";
import { accessInput, AccessSelect } from "@/features/admin/shell/AccessFields";
import { FormDialog } from "@/features/admin/shell/FormDialog";
import { useFindMember } from "@/features/organizations/api";
import { findProblem } from "@/features/organizations/model/organization";
import { act, ask } from "@/shared/lib/act";
import { useOfferWallet, useOpenTransfers, useTransferResponse } from "../api";
import {
  answerProblems,
  ME,
  MEMBER,
  offerProblems,
  offerTo,
  walletDestinations,
} from "../model/transfer";
import { OfferRow } from "./OfferRow";
import { Effect } from "effect";

function TransferDialog(props: { wallet: Wallet; close: () => void }) {
  const wallet = untrack(() => props.wallet);
  const { auth } = useAuth();
  const navigate = useNavigate();
  const { organizations } = useConsoleWorkspace();
  const find = useFindMember(wallet.organization_id ?? "");
  const offer = useOfferWallet(wallet.id);
  const respond = useTransferResponse();
  const pending = () =>
    [find, offer, respond].some((work) => work.result().isPending);
  const [to, setTo] = createSignal("");
  const [email, setEmail] = createSignal("");
  const [error, setError] = createSignal("");
  const options = () =>
    walletDestinations(wallet.organization_id, organizations().data ?? []);
  const mine = () =>
    to() === ME ||
    organizations().data?.find((org) => org.id === to())?.owner_id ===
      auth.profile()?.id;
  /** Their own places need no answer from anyone else. */
  const send = <A,>(call: () => Promise<A>) =>
    ask(call, "Não foi possível transferir. Tente de novo.", {
      ...answerProblems,
      ...offerProblems,
    });
  /** Their own places need no answer from anyone else. */
  const moveNow = (id: string) =>
    send(() => respond.mutateAsync({ id, accept: true })).pipe(
      // No offer is left open for something that didn't work.
      Effect.tapError(() =>
        Effect.ignore(send(() => respond.mutateAsync({ id, accept: false }))),
      ),
    );
  async function submit() {
    const me = auth.profile()?.id;
    const place = to();
    setError("");
    await act(
      Effect.gen(function* () {
        const found =
          place === MEMBER
            ? yield* ask(() => find.mutateAsync(email().trim()), findProblem)
            : undefined;
        const person = place === ME ? me : found?.member_id;
        const sent = yield* send(() =>
          offer.mutateAsync(offerTo(place, person)),
        );
        const now = mine() || person === me;
        if (now) yield* moveNow(sent.id);
        return { now, org: person ? undefined : place };
      }),
      {
        after: ({ now, org }) => {
          toast.success(
            now
              ? "Carteira transferida."
              : "Oferta enviada. Ela vale por 7 dias.",
          );
          props.close();
          if (now)
            void navigate({
              to: "/admin/settings",
              search: { org, wallet: wallet.id },
            });
        },
        onProblem: setError,
      },
    );
  }
  return (
    <FormDialog
      title="Transferir carteira"
      description={wallet.name}
      icon={<ArrowRightLeft />}
      submitLabel={mine() ? "Transferir agora" : "Enviar oferta"}
      pendingLabel="Enviando…"
      pending={pending()}
      error={error()}
      disabled={!to() || (to() === MEMBER && !email().trim())}
      close={props.close}
      onSubmit={(form) => {
        if (form.reportValidity()) void submit();
      }}
    >
      <AccessSelect
        caption="Para onde vai"
        options={options()}
        value={to()}
        disabled={pending()}
        onChange={(value) => {
          setTo(value);
          setError("");
        }}
      />
      <Show when={to() === MEMBER}>
        <InputLabel
          {...accessInput}
          label="E-mail da pessoa"
          type="email"
          required
          autocomplete="off"
          hint="Ela precisa estar na equipe desta organização."
          value={email()}
          disabled={pending()}
          onInput={(event) => {
            setEmail(event.currentTarget.value);
            setError("");
          }}
        />
      </Show>
      <ul class="list-disc space-y-1.5 pl-5 text-muted-foreground">
        <li>Pagamentos, vendedores, webhooks e o app do provedor vão junto.</li>
        <li>As chaves continuam funcionando. Troque-as depois da mudança.</li>
        <Show when={to() && !mine()}>
          <li>
            Nada muda até aceitarem. A oferta vale por 7 dias, e você pode
            retirar antes.
          </li>
        </Show>
      </ul>
    </FormDialog>
  );
}

export function WalletTransfer(props: { wallet: Wallet }) {
  const [open, setOpen] = createSignal(false);
  const transfers = useOpenTransfers();
  const { organizations } = useConsoleWorkspace();
  const nowhere = () =>
    !walletDestinations(
      props.wallet.organization_id,
      organizations().data ?? [],
    ).length;
  return (
    <>
      <OfferRow
        title="Transferir carteira"
        description={
          nowhere()
            ? "Para transferir, crie uma organização ou entre em uma."
            : props.wallet.organization_id
              ? "Passe para outra organização sua ou para uma pessoa da equipe."
              : "Passe para uma organização da qual você faz parte."
        }
        offer={transfers().data?.find(
          (item) => item.wallet_id === props.wallet.id,
        )}
        disabled={nowhere() || transfers().isPending}
        onOffer={() => setOpen(true)}
      />
      <Show when={open()}>
        <TransferDialog wallet={props.wallet} close={() => setOpen(false)} />
      </Show>
    </>
  );
}
