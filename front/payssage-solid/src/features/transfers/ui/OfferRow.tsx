import type { Transfer } from "@trieoh/payssage-api/schemas";
import { Button } from "@trieoh/ui-solid";
import { Show } from "solid-js";
import ArrowRightLeft from "~icons/lucide/arrow-right-left";
import { useAuth } from "@trieoh/identityx-sdk-ts-solid";
import { useConsoleWorkspace } from "@/features/admin/api/useConsoleWorkspace";
import { SettingRow } from "@/features/admin/shell/SettingRow";
import { dateText } from "@/shared/lib/dates";
import { act, ask } from "@/shared/lib/act";
import { useTransferResponse } from "../api";
import { answerProblems, receiverText } from "../model/transfer";

/** Hands something over, or shows the offer that waits for an answer. */
export function OfferRow(props: {
  title: string;
  description: string;
  offer?: Transfer;
  disabled: boolean;
  onOffer: () => void;
}) {
  const { auth } = useAuth();
  const { organizations } = useConsoleWorkspace();
  const respond = useTransferResponse();
  const takeBack = (id: string) =>
    act(
      ask(
        () => respond.mutateAsync({ id, accept: false }),
        "Não foi possível retirar a oferta. Tente de novo.",
        answerProblems,
      ),
      { done: "Oferta retirada." },
    );
  return (
    <SettingRow
      icon={<ArrowRightLeft />}
      title={props.offer ? "Transferência esperando resposta" : props.title}
      description={
        props.offer
          ? `Oferecida para ${receiverText(props.offer, auth.profile()?.id, organizations().data ?? [])} até ${dateText(props.offer.expires_at)}. Nada muda até aceitarem.`
          : props.description
      }
    >
      <Show
        when={props.offer}
        fallback={
          <Button
            variant="outline"
            disabled={props.disabled}
            onClick={() => props.onOffer()}
          >
            Transferir…
          </Button>
        }
      >
        {(offer) => (
          <Button
            variant="outline"
            disabled={respond.result().isPending}
            onClick={() => void takeBack(offer().id)}
          >
            Retirar oferta
          </Button>
        )}
      </Show>
    </SettingRow>
  );
}
