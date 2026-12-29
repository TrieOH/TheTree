import {
  Link,
  useMatch,
  type ErrorComponentProps,
} from "@tanstack/solid-router";
import { Button, buttonVariants } from "@trieoh/ui-solid";
import { createEffect, Show } from "solid-js";
import RefreshCw from "~icons/lucide/refresh-cw";
import TriangleAlert from "~icons/lucide/triangle-alert";
import { Brand } from "./Brand";
import { PageStatus } from "./PageStatus";

/**
 * For a page that crashed. Inside a layout it only takes the place of the page,
 * so the menu still works. Without one it is a whole page, kept plain because
 * whatever it used could be what broke.
 */
export function RouteError(props: ErrorComponentProps) {
  createEffect(
    () => props.error,
    (error) => console.error("[route-error]", error),
  );
  const route = useMatch({
    strict: false,
    shouldThrow: false,
    select: (match) => String(match.routeId),
  });
  const inConsole = () => route()?.startsWith("/admin");
  const inLayout = () => /^\/(admin|auth)\//.test(route() ?? "");
  const status = () => (
    <PageStatus
      class={inConsole() && inLayout() ? undefined : "min-h-0 p-0"}
      icon={<TriangleAlert />}
      title="Algo deu errado"
      description="Esta página encontrou um erro inesperado. Tente recarregar."
      actions={
        <>
          <Button onClick={() => window.location.reload()}>
            <RefreshCw class="size-4" />
            Recarregar página
          </Button>
          {/* Without what is in the address, as that may be the problem. */}
          <Link
            to={inConsole() ? "/admin" : "/"}
            search={{}}
            class={buttonVariants({ variant: "outline" })}
          >
            {inConsole() ? "Ir para a visão geral" : "Voltar ao início"}
          </Link>
        </>
      }
    />
  );
  return (
    <Show
      when={inLayout()}
      fallback={
        <main
          id="main-content"
          tabindex={-1}
          class="flex min-h-dvh flex-col items-center justify-center gap-8 px-5 py-16"
        >
          <Brand />
          {status()}
        </main>
      }
    >
      {status()}
    </Show>
  );
}
