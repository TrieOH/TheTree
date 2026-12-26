import Shield from "~icons/lucide/shield";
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
    title: "Conta e perfil",
    content:
      "Ao criar uma conta ou configurar seu perfil, você fornece informações como e-mail, nome e nome de usuário. Esses dados permitem identificar sua conta, autenticar seu acesso e associar inscrições, compras e certificados ao seu perfil.",
  },
  {
    title: "Inscrições, compras e presentes",
    content:
      "O Univents registra os itens, valores e status dos pedidos para confirmar inscrições, consultar compras e gerar recibos. Se um ingresso for comprado como presente, o nome e o e-mail informados identificam quem vai recebê-lo. A organização do evento pode acessar os dados de inscrição e de pedidos necessários para administrar sua edição.",
  },
  {
    title: "Processamento de pagamentos",
    content:
      "O e-mail e o CPF ou CNPJ podem ser enviados ao serviço de pagamento para processar a transação. No cartão, você informa número, validade e código de segurança em campos do Mercado Pago. O Univents recebe um token para processar o pagamento e não armazena esses três dados do cartão. O CPF ou CNPJ não é gravado no registro do pedido do Univents. O e-mail do pagador pode ficar registrado para identificar a compra e auxiliar no atendimento de reembolsos.",
  },
  {
    title: "Certificados e verificação",
    content:
      "Quando o evento disponibiliza um certificado, seus dados de participação podem ser usados para emiti-lo. Certificados que têm link de verificação podem apresentar informações do documento a quem acessar esse link.",
  },
  {
    title: "Dados armazenados no navegador",
    content:
      "O Univents usa armazenamento no navegador para manter o carrinho, a preferência de tema e informações necessárias para acompanhar o checkout. Limpar os dados locais pode apagar essas preferências e itens ainda não comprados.",
  },
  {
    title: "Análise de uso",
    content:
      "Quando a análise de uso está habilitada, o PostHog registra visualizações de páginas após o login, usando apenas o identificador da conta. Você pode desativar essa coleta nas configurações de privacidade.",
  },
  {
    title: "Suporte e solicitações de privacidade",
    content:
      "Quando você envia um e-mail ao suporte, as informações da mensagem são usadas para atender sua solicitação. Você pode usar o mesmo canal para pedir informações sobre o tratamento dos seus dados, solicitar acesso ou correção e exercer outros direitos previstos na LGPD, conforme aplicável.",
  },
] as const;

function PrivacyRoute() {
  const projectId = import.meta.env.VITE_TRIEOH_AUTH_PROJECT_ID as
    string | undefined;
  const docQuery = useQuery(() => ({
    queryKey: ["univents-legal", "privacy_policy", projectId] as const,
    enabled: Boolean(projectId),
    queryFn: async ({ signal }) => {
      if (!projectId) return null;
      return fetchLegalDocument("privacy_policy", projectId, signal);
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
        icon={<Shield class="size-5" />}
        title="Política de Privacidade"
        description="Veja como o Univents usa informações da sua conta, inscrições e compras para operar a plataforma."
        sections={fallbackSections}
        document={docQuery().data}
      />
    </Show>
  );
}

export const Route = createFileRoute("/privacy")({
  staticData: { publicFooter: true },
  head: () => ({ meta: [{ title: "Política de Privacidade | Univents" }] }),
  component: PrivacyRoute,
});
