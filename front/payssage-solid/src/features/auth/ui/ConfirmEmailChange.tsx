import { Link } from "@tanstack/solid-router";
import { Button, buttonVariants } from "@trieoh/ui-solid";
import { Match, Show, Switch } from "solid-js";
import MailCheck from "~icons/lucide/mail-check";
import MailPlus from "~icons/lucide/mail-plus";
import Unlink from "~icons/lucide/unlink";
import { missingAddress } from "@/features/account/model/security";
import { useConfirmEmailChange } from "../hooks/use-confirm-email-change";
import { AuthStep, BackToSignIn } from "./AuthStep";

/** One of the two links of an email change, opened from its message. */
export function ConfirmEmailChange(props: { token?: string }) {
  const change = useConfirmEmailChange();
  const AskAgain = () => (
    <Link
      to={change.isAuthenticated() ? "/admin/account" : "/auth"}
      class={buttonVariants({ size: "lg", class: "w-full" })}
    >
      {change.isAuthenticated() ? "Abrir minha conta" : "Entrar"}
    </Link>
  );
  return (
    <Switch>
      <Match when={!props.token}>
        <AuthStep
          icon={<Unlink />}
          title="Este link está incompleto"
          description="Ele pode ter sido cortado ao copiar do e-mail. Abra o link de novo ou peça outra troca em Minha conta."
        >
          <AskAgain />
        </AuthStep>
      </Match>
      <Match when={change.dead()}>
        {(reason) => (
          <AuthStep
            icon={<Unlink />}
            title="Este link não vale mais"
            description={reason()}
          >
            <AskAgain />
          </AuthStep>
        )}
      </Match>
      <Match when={change.answer()?.completed}>
        <AuthStep
          done
          icon={<MailCheck />}
          title="E-mail trocado"
          description="Você saiu de todos os aparelhos. Entre de novo com o endereço novo."
        >
          <Button
            class="w-full"
            size="lg"
            disabled={change.pending()}
            onClick={() => void change.signIn()}
          >
            Entrar
          </Button>
        </AuthStep>
      </Match>
      <Match when={change.answer()}>
        {(answer) => (
          <AuthStep
            done
            icon={<MailPlus />}
            title="Falta um endereço"
            description={`Este está confirmado. Agora abra o link que enviamos para o seu e-mail ${missingAddress(answer())}.`}
          >
            <p class="text-center text-sm text-muted-foreground">
              Você já pode fechar esta página.
            </p>
          </AuthStep>
        )}
      </Match>
      <Match when={props.token}>
        {(token) => (
          <AuthStep
            title="Confirmar troca de e-mail"
            description="A troca vale depois que o endereço atual e o novo forem confirmados."
          >
            <Button
              class="w-full"
              size="lg"
              disabled={change.pending()}
              onClick={() => void change.confirm(token())}
            >
              {change.pending() ? "Confirmando…" : "Confirmar este endereço"}
            </Button>
            <Show when={!change.isAuthenticated()}>
              <BackToSignIn />
            </Show>
          </AuthStep>
        )}
      </Match>
    </Switch>
  );
}
