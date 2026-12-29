import { Link } from "@tanstack/solid-router";
import { useAuth } from "@trieoh/identityx-sdk-ts-solid";
import { buttonVariants } from "@trieoh/ui-solid";
import { Show } from "solid-js";
import { NotFound } from "@/shared/ui/NotFound";
import { CoinPage } from "./CoinPage";

/** For an address outside the console: a whole page of its own. */
export function NotFoundPage() {
  const { isAuthenticated } = useAuth();
  return (
    <CoinPage>
      <NotFound class="min-h-0 p-0">
        <Show when={isAuthenticated()}>
          <Link to="/admin" class={buttonVariants()}>
            Abrir o painel
          </Link>
        </Show>
        <Link
          to="/"
          class={buttonVariants({
            variant: isAuthenticated() ? "outline" : "default",
          })}
        >
          Voltar ao início
        </Link>
      </NotFound>
    </CoinPage>
  );
}
