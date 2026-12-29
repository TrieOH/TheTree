import type { Seller, Wallet } from "@trieoh/payssage-api/schemas";
import { toast } from "@trieoh/ui-solid";
import { createSignal } from "solid-js";
import Pause from "~icons/lucide/pause";
import Play from "~icons/lucide/play";
import Plug from "~icons/lucide/plug-zap";
import Unplug from "~icons/lucide/unplug";
import { act, ask } from "@/shared/lib/act";
import { shortId } from "@/shared/lib/text";
import { RowMenu } from "@/shared/ui/RowMenu";
import { connectUrl, usePauseSeller } from "../api";
import { connectProblems } from "./ConnectSellerDialog";

/** What can be done to one seller, by who administers the wallet. */
export function SellerMenu(props: {
  wallet: Wallet;
  seller: Seller;
  onDisconnect: () => void;
}) {
  const pause = usePauseSeller(props.wallet);
  const [going, setGoing] = createSignal(false);
  const toggle = (paused: boolean) =>
    act(
      ask(
        () => pause.mutateAsync({ id: props.seller.id, paused }),
        "Não foi possível mudar. Tente de novo.",
      ),
      {
        done: paused
          ? "Vendedor pausado. Novos pagamentos para ele serão recusados."
          : "Vendedor ativo de novo.",
      },
    );
  async function reconnect() {
    const { id, provider } = props.seller;
    setGoing(true);
    await act(
      ask(
        () => connectUrl(provider, props.wallet, id),
        "Não foi possível abrir o provedor. Tente de novo.",
        connectProblems,
      ),
      {
        after: (url) => window.location.assign(url),
        onProblem: (text) => {
          setGoing(false);
          toast.error(text);
        },
      },
    );
  }
  return (
    <RowMenu
      label={`Ações do vendedor ${shortId(props.seller.id)}`}
      disabled={going() || pause.result().isPending}
      items={[
        ...(props.seller.connected
          ? []
          : [
              {
                id: "connect",
                label: "Conectar de novo",
                icon: <Plug />,
                onSelect: () => void reconnect(),
              },
            ]),
        {
          id: "pause",
          label: props.seller.paused ? "Retomar" : "Pausar",
          icon: props.seller.paused ? <Play /> : <Pause />,
          onSelect: () => void toggle(!props.seller.paused),
        },
        ...(props.seller.connected
          ? [
              {
                id: "disconnect",
                label: "Desconectar",
                icon: <Unplug />,
                destructive: true,
                onSelect: () => props.onDisconnect(),
              },
            ]
          : []),
      ]}
    />
  );
}
