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

function OrganizerPage() {
  return (
    <div class="relative min-h-screen overflow-x-hidden bg-background pb-20 text-foreground antialiased md:pb-0">
      <div class="mx-auto max-w-6xl px-4 sm:px-6 lg:px-8">
        {/* Pulled up so the first section's title peeks in above the fold: cut-off
            content is the cue that the page keeps going. */}
        <header class="space-y-6 pb-12 md:pb-16">
          <div class="flex h-16 items-center justify-between gap-4 pr-10">
            <div class="size-10">
              <Logo home variant="icon" priority imgClassName="object-left" />
            </div>
            <nav aria-label="Principal" class="flex items-center gap-1">
              <Link
                to="/"
                class={buttonVariants({ variant: "ghost", size: "sm" })}
              >
                Início
              </Link>
              <Link
                to="/events"
                class={buttonVariants({ variant: "ghost", size: "sm" })}
              >
                Eventos
              </Link>
            </nav>
          </div>
          <div class="max-w-2xl space-y-5 pt-6">
            <h1 class="font-heading text-4xl font-semibold leading-[1.05] tracking-tight md:text-6xl">
              Organize seus eventos,
              <br />
              <span class="text-muted-foreground">do cadastro à venda.</span>
            </h1>
            <p class="text-base leading-relaxed text-muted-foreground">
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
              Taxa de 5% sobre as vendas. Dúvidas sobre condições?{" "}
              <Link to="/contact" class="underline underline-offset-4">
                Fale com a gente
              </Link>
              .
            </p>
          </div>
        </header>

        <div class="space-y-20 md:space-y-28">
        <Reveal as="section" class="space-y-8 md:space-y-12">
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

        <Reveal as="section" class="space-y-8 md:space-y-12">
          <div class="text-center">
            <h2 id="org-price" class="text-2xl font-semibold md:text-4xl">
              Quanto custa
            </h2>
            <p class="text-muted-foreground">Uma taxa só, sobre o que você vende</p>
          </div>
          <Card class="grid gap-8 p-6 md:grid-cols-2 md:items-center md:gap-12 md:p-10">
            <div class="space-y-3">
              <p class="text-6xl font-semibold tracking-tight md:text-7xl">
                5%
              </p>
              <p class="text-base leading-relaxed text-muted-foreground">
                A Univents cobra 5% sobre as vendas realizadas pelo evento.
                Você acompanha cada pedido e cada valor no painel de vendas.
              </p>
              <Link
                to="/contact"
                class="inline-block text-sm font-medium underline underline-offset-4"
              >
                Tem dúvidas sobre condições? Fale com a gente
              </Link>
            </div>
            <div class="divide-y divide-border rounded-xl border border-border text-sm">
              <p class="px-4 py-3 text-xs uppercase tracking-wider text-muted-foreground">
                Exemplo de cálculo
              </p>
              <dl class="divide-y divide-border">
                <div class="flex items-center justify-between px-4 py-3">
                  <dt class="text-muted-foreground">Vendas do evento</dt>
                  <dd class="font-medium">R$ 1.000,00</dd>
                </div>
                <div class="flex items-center justify-between px-4 py-3">
                  <dt class="text-muted-foreground">Taxa da Univents (5%)</dt>
                  <dd class="font-medium">− R$ 50,00</dd>
                </div>
                <div class="flex items-center justify-between bg-muted/40 px-4 py-3">
                  <dt class="font-medium">Você recebe</dt>
                  <dd class="text-base font-semibold">R$ 950,00</dd>
                </div>
              </dl>
            </div>
          </Card>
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
