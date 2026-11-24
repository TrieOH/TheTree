import { Link } from "@tanstack/solid-router";
import { Match, Switch, createSignal, onCleanup, onSettled } from "solid-js";
import { buttonVariants, Button } from "@trieoh/ui-solid";
import ArrowRight from "~icons/lucide/arrow-right";
import CircleCheck from "~icons/lucide/circle-check";
import CircleAlert from "~icons/lucide/circle-alert";
import LoaderCircle from "~icons/lucide/loader-circle";
import { toast } from "@/shared/ui/toast";
import { classifyError } from "@/shared/lib/service-error";

type VerifyResult = { success: boolean; message?: string };
type Verification =
  | { kind: "loading" | "verified" }
  | { kind: "error"; message: string };

export function VerifyEmailStatus(props: {
  token: string;
  verify: (token: string) => Promise<VerifyResult>;
  onVerified: (retried: boolean) => Promise<void>;
  redirectTo: string;
  returnTo?: string;
}) {
  const [state, setState] = createSignal<Verification>({ kind: "loading" });

  let pending = false;
  let active = true;
  onCleanup(() => { active = false; });

  async function verify(token: string, retried = false) {
    if (pending) return;
    pending = true;
    setState({ kind: "loading" });

    const showError = (message: string) => {
      if (!active) return;
      setState({ kind: "error", message });
      if (retried) toast.error(message);
    };

    let result: VerifyResult;
    try {
      result = await props.verify(token);
    } catch (error) {
      showError(classifyError(error).message);
      return;
    } finally {
      pending = false;
    }
    if (!active) return;

    if (!result.success) {
      const failure = classifyError(result);
      showError(failure.transient
        ? failure.message
        : result.message || "Não foi possível confirmar este endereço.");
      return;
    }

    setState({ kind: "verified" });
    if (retried) toast.success("E-mail verificado com sucesso.");
    await props.onVerified(retried);
  }

  onSettled(() => {
    void verify(props.token);
  });

  const error = () => {
    const current = state();
    return current.kind === "error" ? current.message : undefined;
  };

  return (
    <div class="grid min-h-36 content-start gap-5">
      <Switch>
        <Match when={state().kind === "loading"}>
          <div role="status" class="space-y-2">
            <h1 class="flex items-center gap-2.5 text-xl font-semibold tracking-tight sm:text-2xl">
              <LoaderCircle class="size-5 shrink-0 animate-spin motion-reduce:animate-none text-muted-foreground" aria-hidden="true" />
              Verificando seu e-mail
            </h1>
            <p class="text-sm leading-relaxed text-muted-foreground">
              A confirmação pode levar alguns segundos.
            </p>
          </div>
        </Match>
        <Match when={state().kind === "verified"}>
          <div role="status" class="space-y-2">
            <h1 class="flex items-center gap-2.5 text-xl font-semibold tracking-tight sm:text-2xl">
              <CircleCheck class="size-5 shrink-0 text-emerald-600 dark:text-emerald-400" aria-hidden="true" />
              E-mail confirmado
            </h1>
            <p class="text-sm leading-relaxed text-muted-foreground">
              Sua conta está pronta para acessar o Univents.
            </p>
          </div>
          <Link to="/auth" search={{ redirect: props.redirectTo }} class={buttonVariants({ class: "h-10 w-full justify-between" })}>
            Entrar na minha conta
            <ArrowRight class="size-4" aria-hidden="true" />
          </Link>
        </Match>
        <Match when={error()}>
          <div class="space-y-2">
            <h1 class="flex items-center gap-2.5 text-xl font-semibold tracking-tight sm:text-2xl">
              <CircleAlert class="size-5 shrink-0 text-destructive" aria-hidden="true" />
              Falha na verificação
            </h1>
            <p role="alert" class="text-sm leading-relaxed text-muted-foreground">{error()}</p>
          </div>
          <div class="flex flex-wrap items-center gap-x-4 gap-y-2">
            <Button type="button" variant="outline" onClick={() => void verify(props.token, true)}>
              Tentar novamente
            </Button>
            <Link
              to="/auth/verify"
              search={{ token: "", returnTo: props.returnTo }}
              class="rounded-sm text-sm font-medium underline-offset-4 hover:underline"
            >
              Solicitar novo link
            </Link>
          </div>
        </Match>
      </Switch>
    </div>
  );
}
