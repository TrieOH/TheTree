import FileText from "~icons/lucide/file-text";
import { createFileRoute } from "@tanstack/solid-router";
import {
  fetchLegalDocument,
  LegalDocumentState,
  useQuery,
} from "@trieoh/front-core-solid";
import { Show } from "solid-js";
import { LegalPage } from "@/widgets/legal/LegalPage";

const fallbackSections = [
  {
    title: "Uso da plataforma",
    content:
      "O Univents reúne páginas de eventos e ferramentas para inscrição, compra de ingressos e produtos, consulta à programação e acesso a certificados quando disponibilizados pela organização.",
  },
  {
    title: "Conta e perfil",
    content:
      "Use dados corretos ao configurar seu perfil e mantenha suas credenciais protegidas. Ao comprar um ingresso para outra pessoa, confira o nome e o e-mail do destinatário antes de confirmar.",
  },
  {
    title: "Eventos e participação",
    content:
      "A organização do evento publica as informações da edição, como datas, local, programação, vagas e opções de inscrição. Confira esses dados na página do evento. Para dúvidas sobre participação ou alterações na programação, procure a organização pelo contato informado no evento.",
  },
  {
    title: "Pedidos e pagamentos",
    content:
      "Confira os itens e o valor total antes de concluir o pedido. As formas de pagamento disponíveis aparecem no checkout. Um pedido pendente aguarda confirmação. No Pix, pague dentro do prazo exibido na tela. Você pode acompanhar o status e baixar o recibo de um pedido confirmado pela área de compras.",
  },
  {
    title: "Cancelamentos e reembolsos",
    content:
      "Para solicitar ajuda com cancelamento ou reembolso, entre em contato com a organização do evento ou com o suporte do Univents e informe o número do pedido. Sair da tela de pagamento não cancela o pedido. Seus direitos aplicáveis à compra permanecem preservados.",
  },
  {
    title: "Uso responsável",
    content:
      "Respeite os demais participantes e organizadores. Não use a plataforma para se passar por outra pessoa, acessar contas sem autorização ou interferir no funcionamento do serviço.",
  },
] as const;

function TermsRoute() {
  const projectId = import.meta.env.VITE_TRIEOH_AUTH_PROJECT_ID as
    string | undefined;
  const docQuery = useQuery(() => ({
    queryKey: ["univents-legal", "terms", projectId] as const,
    enabled: Boolean(projectId),
    queryFn: async ({ signal }) => {
      if (!projectId) return null;
      return fetchLegalDocument("terms", projectId, signal);
    },
  }));

  return (
    <Show
      when={!projectId || (!docQuery().isPending && !docQuery().isError)}
      fallback={
        <div class="mx-auto max-w-[76ch] px-4 py-8">
          <LegalDocumentState
            locale="pt"
            loading={docQuery().isPending}
            failed={docQuery().isError}
            retry={() => void docQuery().refetch()}
          />
        </div>
      }
    >
      <LegalPage
        icon={<FileText class="size-5" />}
        title="Termos de uso"
        description="Conheça as condições de uso da plataforma ao navegar, participar de eventos ou realizar uma compra."
        sections={fallbackSections}
        document={docQuery().data}
      />
    </Show>
  );
}

export const Route = createFileRoute("/terms")({
  staticData: { publicFooter: true },
  head: () => ({ meta: [{ title: "Termos de uso | Univents" }] }),
  component: TermsRoute,
});
