import { createEffect } from "solid-js";
import { Link, useRouter, type ErrorComponentProps } from "@tanstack/solid-router";
import { Button, StatusPage, buttonVariants } from "@trieoh/ui-solid";
import Compass from "~icons/lucide/compass";
import TriangleAlert from "~icons/lucide/triangle-alert";
import { classifyError } from "@/shared/lib/service-error";
import { serviceHealth } from "@/shared/lib/service-health";

function HomeLink(props: { main?: boolean }) {
  return (
    <Link
      to="/"
      class={buttonVariants({ variant: props.main ? "default" : "outline" })}
    >
      Ir para o início
    </Link>
  );
}

/**
 * A route that failed to load or render. It takes the place of that route only
 * (inside the app layout), so the dock and everything around it stay usable.
 * Failures from a backend read as "try again"; anything else is a bug, and says
 * so instead of showing a raw message.
 */
export function RouteError(props: ErrorComponentProps) {
  const router = useRouter();
  // The panel hides the raw message on purpose; keep it reachable for debugging.
  createEffect(
    () => props.error,
    (error) => console.error("[route-error]", error),
  );
  const failure = () => classifyError(props.error);
  const fromService = () => failure().transient || failure().kind === "unauthorized";

  const retry = () => {
    serviceHealth.requestRetry();
    props.reset();
    void router.invalidate();
  };

  return (
    <StatusPage
      icon={<TriangleAlert />}
      title={fromService() ? "Não foi possível abrir esta página" : "Algo deu errado"}
      description={
        fromService()
          ? failure().message
          : "Ocorreu um erro inesperado ao exibir esta página. Tente novamente."
      }
      actions={
        <>
          <Button onClick={retry}>Tentar novamente</Button>
          <HomeLink />
        </>
      }
    />
  );
}

/** The root's own error boundary: nothing above it provides the page frame. */
export function RootError(props: ErrorComponentProps) {
  return (
    <main id="main-content" tabindex="-1">
      <RouteError {...props} />
    </main>
  );
}

export function NotFoundPage() {
  return (
    <StatusPage
      icon={<Compass />}
      title="Página não encontrada"
      description="O endereço que você abriu não existe ou foi movido."
      actions={<HomeLink main />}
    />
  );
}
