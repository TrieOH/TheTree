import { createFileRoute, Link } from "@tanstack/solid-router";
import { Card, buttonVariants } from "@trieoh/ui-solid";
import { For } from "solid-js";
import Logo from "@/shared/ui/Logo";
import { Reveal } from "@/shared/ui/Reveal";
import { Footer } from "@/widgets/landing/ui/Footer";

export const Route = createFileRoute("/organizar")({
  head: () => ({ meta: [{ title: "Organizar eventos - Univents" }] }),
  component: OrganizerPage,
});

const features = [
  [
    "Eventos e edições",
    "Cadastre o evento e publique uma edição com datas, local e janela de inscrição.",
  ],
  [
    "Ingressos",
    "Crie tipos de ingresso gratuitos ou pagos, com limite de vagas.",
  ],
  [
    "Programação",
    "Monte as atividades por horário e controle as vagas de cada uma.",
  ],
  [
    "Produtos",
    "Venda itens do evento, com variações, imagens e estoque.",
  ],
  [
    "Crachás, certificados e assinaturas",
    "Desenhe os modelos no editor e emita para os participantes.",
  ],
  [
    "Vendas e equipe",
    "Acompanhe os pedidos, faça reembolsos e convide pessoas para ajudar.",
  ],
];

const steps = [
  ["01", "Crie o evento", "Informe nome, sigla e e-mail de contato."],
  [
    "02",
    "Configure a edição",
    "Adicione ingressos, produtos e programação e conecte o recebimento de pagamentos.",
  ],
  ["03", "Publique", "Quando estiver pronto, publique a edição para o público."],
];

function PriceCard() {
  return (
    <Card class="space-y-5 p-5">
      <div class="flex items-center justify-between gap-3">
        <h2 class="text-base font-semibold">Quanto custa</h2>
        <span class="text-sm text-muted-foreground">Por venda</span>
      </div>
      <div class="space-y-2">
        <p class="text-6xl font-semibold tracking-tight">5%</p>
        <p class="text-sm leading-relaxed text-muted-foreground">
          A Univents cobra 5% de cada venda feita pelo evento, aplicada a cada
          pedido. Você acompanha os pedidos e os valores no painel de vendas.
        </p>
      </div>
      <div class="divide-y divide-border rounded-lg border border-border text-sm">
        <p class="px-3 py-2 text-xs uppercase tracking-wider text-muted-foreground">
          Exemplo de uma venda
        </p>
        <dl class="divide-y divide-border">
          <div class="flex items-center justify-between px-3 py-2.5">
            <dt class="text-muted-foreground">Ingresso vendido</dt>
            <dd class="font-medium">R$ 100,00</dd>
          </div>
          <div class="flex items-center justify-between px-3 py-2.5">
            <dt class="text-muted-foreground">Taxa da Univents (5%)</dt>
            <dd class="font-medium">− R$ 5,00</dd>
          </div>
          <div class="flex items-center justify-between bg-muted/40 px-3 py-2.5">
            <dt class="font-medium">Você recebe</dt>
            <dd class="text-base font-semibold">R$ 95,00</dd>
          </div>
        </dl>
      </div>
    </Card>
  );
}

function OrganizerPage() {
  return (
    <div class="relative min-h-screen overflow-x-hidden bg-background pb-20 text-foreground antialiased md:pb-0">
      <div class="mx-auto max-w-6xl px-4 sm:px-6 lg:px-8">
        <header class="flex h-16 items-center justify-between gap-4 pr-10">
          <div class="size-10">
            <Logo home variant="icon" priority imgClassName="object-left" />
          </div>
          <Link
            to="/"
            class={buttonVariants({ variant: "ghost", size: "sm" })}
          >
            Para participantes
          </Link>
        </header>

        {/* Same grid and height as the home hero, so moving between the two
            keeps everything in place. The next section's title peeks in. */}
        <section
          aria-labelledby="org-title"
          class="grid items-start gap-10 pb-12 pt-6 lg:min-h-[calc(100svh-21rem)] lg:grid-cols-[minmax(0,1fr)_28rem] lg:gap-16 lg:pt-8"
        >
          <div class="space-y-6">
            <h1
              id="org-title"
              class="font-heading text-4xl font-semibold leading-[1.05] tracking-tight sm:text-5xl md:text-6xl"
            >
              Organize seus eventos,
              <br />
              <span class="text-muted-foreground">do cadastro à venda.</span>
            </h1>
            <p class="max-w-xl text-base leading-relaxed text-muted-foreground">
              Cadastre o evento, configure ingressos, produtos e programação, e
              acompanhe as vendas pelo painel.
            </p>
            <div class="flex flex-wrap gap-3">
              <Link to="/admin/events" class={buttonVariants({ size: "lg" })}>
                Abrir o painel
              </Link>
              <Link
                to="/events"
                class={buttonVariants({ size: "lg", variant: "outline" })}
              >
                Ver eventos publicados
              </Link>
            </div>
            <p class="text-sm text-muted-foreground">
              Dúvidas sobre condições?{" "}
              <Link to="/contact" class="underline underline-offset-4">
                Fale com a gente
              </Link>
              .
            </p>
          </div>
          <PriceCard />
        </section>

        <div class="space-y-20 md:space-y-28">
        <Reveal
          as="section"
          rootMargin="0px"
          class="space-y-8 md:space-y-12"
        >
          <div class="space-y-2 text-center">
            <p class="text-xs uppercase tracking-wider text-muted-foreground md:text-sm">
              Para organizadores
            </p>
            <h2 class="text-2xl font-semibold md:text-4xl">
              O que o painel faz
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
                  <h3 class="text-base font-medium md:text-lg">
                    {feature[0]}
                  </h3>
                  <p class="text-sm leading-relaxed text-muted-foreground">
                    {feature[1]}
                  </p>
                </div>
              )}
            </For>
          </Reveal>
        </Reveal>

        <Reveal as="section" class="space-y-8 pb-20 md:space-y-12 md:pb-28">
          <div class="text-center">
            <h2 class="text-2xl font-semibold md:text-4xl">Como começar</h2>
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
        </div>
      </div>
      <Footer />
    </div>
  );
}
