import { Link } from "@tanstack/solid-router";
import { Card, buttonVariants } from "@trieoh/ui-solid";
import { For } from "solid-js";
import { Reveal } from "@/shared/ui/Reveal";
import { FAQSection, type FAQItem } from "./FAQSection";

const steps = [
  [
    "01",
    "Encontre o evento",
    "Navegue pelos eventos publicados. Não precisa de conta para ver ingressos, programação e produtos.",
  ],
  [
    "02",
    "Monte o seu pedido",
    "Adicione ingressos e produtos ao carrinho do evento e confira tudo antes de pagar.",
  ],
  [
    "03",
    "Pague e acompanhe",
    "Pague por Pix ou cartão. O pedido e o ingresso ficam em Perfil › Compras.",
  ],
];

const features = [
  [
    "Ingressos gratuitos e pagos",
    "Cada evento define seus tipos de ingresso, com o número de vagas restantes em tempo real.",
  ],
  [
    "Programação do evento",
    "Veja as atividades por horário e inscreva-se nas que quiser participar.",
  ],
  [
    "Produtos do evento",
    "Camisetas e outros itens oficiais, com variações e estoque visíveis.",
  ],
  [
    "Pix ou cartão de crédito",
    "O pagamento é processado pelo Mercado Pago e o status da compra atualiza sozinho.",
  ],
  [
    "Ingresso de presente",
    "Compre um ingresso para outra pessoa: ela recebe as instruções por e-mail.",
  ],
  [
    "Crachás e certificados",
    "Sua participação gera crachás e certificados guardados no seu perfil.",
  ],
];

const faqs: FAQItem[] = [
  {
    question: "Preciso de conta para ver os eventos?",
    answer:
      "Não. Eventos, ingressos e programação são públicos. A conta é pedida só na hora de comprar ou se inscrever em uma atividade.",
  },
  {
    question: "Onde fica o meu ingresso depois de comprar?",
    answer:
      "No seu perfil, na aba Compras. Abra o pedido para ver os itens e o status do pagamento.",
  },
  {
    question: "Posso comprar um ingresso para outra pessoa?",
    answer:
      "Sim. No checkout, marque que o ingresso é um presente e informe o nome e o e-mail de quem vai receber.",
  },
  {
    question: "Quais formas de pagamento posso usar?",
    answer:
      "Pix e cartão de crédito, quando o evento tem o recebimento configurado. Eventos gratuitos não pedem dados de pagamento.",
  },
  {
    question: "E se eu precisar de reembolso ou tiver outra dúvida?",
    answer:
      "Reembolsos são feitos pelo organizador do evento. Use o contato do evento ou a nossa página de contato.",
  },
];

export function HomeInfo() {
  return (
    <div class="space-y-20 pb-20 md:space-y-32 md:pb-32">
      <Reveal
        as="section"
        rootMargin="0px"
        class="space-y-8 md:space-y-12"
      >
        <div class="space-y-2 text-center">
          <p class="text-xs uppercase tracking-wider text-muted-foreground md:text-sm">
            Para participantes
          </p>
          <h2 class="text-2xl font-semibold md:text-4xl">
            Tudo para curtir seus
            <br class="hidden md:block" /> eventos favoritos.
          </h2>
        </div>
        <Reveal
          stagger={0.06}
          rootMargin="0px"
          class="grid gap-x-6 gap-y-8 sm:grid-cols-2 md:gap-x-8 md:gap-y-12 lg:grid-cols-3"
        >
          <For each={features}>
            {(feature) => (
              <div class="space-y-2">
                <h3 class="text-base font-medium md:text-lg">{feature[0]}</h3>
                <p class="text-sm leading-relaxed text-muted-foreground">
                  {feature[1]}
                </p>
              </div>
            )}
          </For>
        </Reveal>
      </Reveal>

      <Reveal as="section" class="space-y-8 md:space-y-12">
        <div id="how" class="scroll-mt-20 text-center">
          <h2 class="text-2xl font-semibold md:text-4xl">Como funciona</h2>
          <p class="text-muted-foreground">Simples assim</p>
        </div>
        <Reveal
          as="ol"
          stagger={0.08}
          class="grid gap-6 md:grid-cols-3 md:gap-8"
        >
          <For each={steps}>
            {(step) => (
              <li class="space-y-3 md:space-y-4">
                <span class="text-3xl font-semibold text-muted md:text-4xl">
                  {step[0]}
                </span>
                <h3 class="text-lg font-medium md:text-xl">{step[1]}</h3>
                <p class="text-sm leading-relaxed text-muted-foreground md:text-base">
                  {step[2]}
                </p>
              </li>
            )}
          </For>
        </Reveal>
      </Reveal>

      <section
        aria-labelledby="faq-title"
        class="mx-auto max-w-2xl space-y-6"
      >
        <h2 id="faq-title" class="text-center text-2xl font-semibold md:text-3xl">
          Perguntas frequentes
        </h2>
        <FAQSection items={faqs} />
      </section>

      <Card class="flex flex-col items-start justify-between gap-4 p-6 sm:flex-row sm:items-center md:p-8">
        <div class="space-y-1">
          <h2 class="text-lg font-semibold md:text-xl">Organiza eventos?</h2>
          <p class="text-sm text-muted-foreground">
            Crie eventos, venda ingressos e acompanhe as inscrições em um só
            lugar.
          </p>
        </div>
        <Link
          to="/organizar"
          class={buttonVariants({ variant: "outline", size: "lg" })}
        >
          Conhecer a área do organizador
        </Link>
      </Card>
    </div>
  );
}
