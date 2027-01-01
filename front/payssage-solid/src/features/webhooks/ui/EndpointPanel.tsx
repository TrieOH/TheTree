import type {
  Wallet,
  WebhookDeliveryStatus,
  WebhookEndpoint,
} from "@trieoh/payssage-api/schemas";
import { AlertModal, Button, toast } from "@trieoh/ui-solid";
import { createSignal, untrack } from "solid-js";
import Pause from "~icons/lucide/pause";
import Pencil from "~icons/lucide/pencil";
import Play from "~icons/lucide/play";
import RefreshCw from "~icons/lucide/refresh-cw";
import Send from "~icons/lucide/send";
import Trash from "~icons/lucide/trash-2";
import { RowMenu } from "@/shared/ui/RowMenu";
import { SecretField } from "@/shared/ui/SecretField";
import { SectionHeader } from "@/shared/ui/SectionHeader";
import { act, ask } from "@/shared/lib/act";
import {
  useChangeEndpoint,
  useDeleteEndpoint,
  useRotateSecret,
  useTestEndpoint,
} from "../api";
import { Deliveries } from "./Deliveries";

const questions = {
  rotate: {
    title: "Trocar o segredo?",
    description:
      "O segredo atual para de assinar na hora. Seu app recusa os eventos até usar o novo.",
    confirm: "Trocar segredo",
  },
  remove: {
    title: "Excluir este endpoint?",
    description:
      "Ele para de receber eventos e as entregas dele somem. Isso não pode ser desfeito.",
    confirm: "Excluir",
  },
};

function notifyTestResult(status: string, code?: number | null) {
  if (status === "delivered") {
    toast.success("O endpoint recebeu o teste.");
    return;
  }
  if (status === "pending") {
    toast.success("Teste enviado. Veja a resposta nas entregas.");
    return;
  }
  toast.error(
    code ? `O endpoint respondeu ${code}.` : "O endpoint não respondeu.",
  );
}

/** One endpoint: its secret, what can be done to it and what it was sent. */
export function EndpointPanel(props: {
  wallet: Wallet;
  endpoint: WebhookEndpoint;
  status?: WebhookDeliveryStatus;
  onStatus: (status?: WebhookDeliveryStatus) => void;
  onEdit: () => void;
}) {
  // The panel is made again for another endpoint.
  const endpoint = untrack(() => props.endpoint);
  const { id } = endpoint;
  const failed = "Não foi possível concluir. Tente de novo.";

  const change = useChangeEndpoint(id);
  const remove = useDeleteEndpoint(endpoint);
  const rotate = useRotateSecret(id);
  const test = useTestEndpoint(endpoint);

  const [asking, setAsking] = createSignal<keyof typeof questions>("rotate");
  const [open, setOpen] = createSignal(false);

  const question = (what: keyof typeof questions) => {
    setAsking(what);
    setOpen(true);
  };

  const pause = (paused: boolean) =>
    act(
      ask(() => change.mutateAsync({ paused }), failed),
      {
        done: paused
          ? "Envio pausado. Os eventos ficam esperando."
          : "Envio retomado. Os eventos que esperavam saem agora.",
      },
    );

  const sendTest = () =>
    act(
      ask(() => test.mutateAsync(), failed),
      {
        after: ({ status, response_status }) =>
          notifyTestResult(status, response_status),
      },
    );

  async function confirm() {
    const action =
      asking() === "rotate"
        ? act(
            ask(() => rotate.mutateAsync(), failed),
            { done: "Segredo trocado." },
          )
        : act(
            ask(() => remove.mutateAsync(), failed),
            { done: "Endpoint excluído." },
          );
    await action;
    setOpen(false);
  }

  return (
    <section>
      <SectionHeader
        title={props.endpoint.name}
        description={props.endpoint.url}
      >
        <div class="flex items-center gap-1">
          <Button
            size="sm"
            variant="outline"
            disabled={test.result().isPending}
            onClick={() => void sendTest()}
          >
            <Send class="size-4" />
            {test.result().isPending ? "Testando…" : "Testar"}
          </Button>
          <RowMenu
            label={`Ações de ${props.endpoint.name}`}
            disabled={change.result().isPending}
            items={[
              {
                id: "edit",
                label: "Editar",
                icon: <Pencil />,
                onSelect: () => props.onEdit(),
              },
              {
                id: "pause",
                label: props.endpoint.paused ? "Retomar envio" : "Pausar envio",
                icon: props.endpoint.paused ? <Play /> : <Pause />,
                onSelect: () => void pause(!props.endpoint.paused),
              },
              {
                id: "rotate",
                label: "Trocar segredo",
                icon: <RefreshCw />,
                onSelect: () => question("rotate"),
              },
              { id: "line", separator: true },
              {
                id: "delete",
                label: "Excluir",
                icon: <Trash />,
                destructive: true,
                onSelect: () => question("remove"),
              },
            ]}
          />
        </div>
      </SectionHeader>
      <div class="grid gap-x-6 gap-y-2 rounded-xl border border-border bg-card px-4 py-3 text-sm sm:grid-cols-[1fr_minmax(0,20rem)] sm:items-center">
        <div>
          <p class="font-medium">Segredo da assinatura</p>
          <p class="mt-0.5 text-[13px] text-muted-foreground">
            Confira com ele o cabeçalho X-Payssage-Signature de cada evento.
          </p>
        </div>
        <SecretField
          value={props.endpoint.secret}
          label="Segredo da assinatura"
        />
      </div>
      <Deliveries
        wallet={props.wallet}
        endpointId={id}
        status={props.status}
        onStatus={props.onStatus}
      />
      <AlertModal
        open={open()}
        onOpenChange={setOpen}
        variant="destructive"
        title={questions[asking()].title}
        description={questions[asking()].description}
        confirmLabel={questions[asking()].confirm}
        cancelLabel="Voltar"
        loading={rotate.result().isPending || remove.result().isPending}
        onConfirm={confirm}
      />
    </section>
  );
}
