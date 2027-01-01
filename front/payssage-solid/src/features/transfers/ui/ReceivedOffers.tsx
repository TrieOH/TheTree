import type { Transfer } from "@trieoh/payssage-api/schemas";
import { useAuth } from "@trieoh/identityx-sdk-ts-solid";
import { Button } from "@trieoh/ui-solid";
import { For, untrack } from "solid-js";
import ArrowRightLeft from "~icons/lucide/arrow-right-left";
import { useConsoleWorkspace } from "@/features/admin/api/useConsoleWorkspace";
import { Notice, Notices } from "@/features/admin/shell/Notices";
import { dateText } from "@/shared/lib/dates";
import { act, ask } from "@/shared/lib/act";
import { useOpenTransfers, useTransferResponse } from "../api";
import { answerProblems, receiverText } from "../model/transfer";

/** What other people want to hand over to the person. With none, it takes no space. */
export function ReceivedOffers(props: { kind: "wallet" | "organization" }) {
  const wallets = untrack(() => props.kind === "wallet");
  const { auth } = useAuth();
  const { organizations } = useConsoleWorkspace();
  const transfers = useOpenTransfers();
  const respond = useTransferResponse();
  const received = () =>
    (transfers().data ?? []).filter(
      (item) =>
        item.offered_by !== auth.profile()?.id &&
        Boolean(wallets ? item.wallet_id : item.organization_id),
    );
  const receiver = (offer: Transfer) =>
    receiverText(offer, auth.profile()?.id, organizations().data ?? []);
  const reply = (id: string, accept: boolean) =>
    act(
      ask(
        () => respond.mutateAsync({ id, accept }),
        "Não foi possível responder. Tente de novo.",
        answerProblems,
      ),
      { done: accept ? "Transferência aceita." : "Transferência recusada." },
    );
  return (
    <Notices label="Transferências recebidas">
      <For each={received()}>
        {(offer) => (
          <Notice
            icon={<ArrowRightLeft />}
            actions={
              <>
                <Button
                  size="sm"
                  variant="ghost"
                  disabled={respond.result().isPending}
                  onClick={() => void reply(offer.id, false)}
                >
                  Recusar
                </Button>
                <Button
                  size="sm"
                  disabled={respond.result().isPending}
                  onClick={() => void reply(offer.id, true)}
                >
                  Aceitar
                </Button>
              </>
            }
          >
            {wallets ? "A carteira " : "A organização "}
            <strong class="font-semibold">{offer.name}</strong> foi oferecida
            para {receiver(offer)}. Responda até {dateText(offer.expires_at)}.
          </Notice>
        )}
      </For>
    </Notices>
  );
}
