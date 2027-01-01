import { useAuth } from "@trieoh/identityx-sdk-ts-solid";
import { AlertModal, Button } from "@trieoh/ui-solid";
import { createSignal, Show } from "solid-js";
import Key from "~icons/lucide/key-round";
import LogOut from "~icons/lucide/log-out";
import Mail from "~icons/lucide/mail";
import MonitorSmartphone from "~icons/lucide/monitor-smartphone";
import { SettingGroup } from "@/features/admin/shell/SettingGroup";
import { SettingRow } from "@/features/admin/shell/SettingRow";
import { useLogout } from "@/features/auth/hooks/use-logout";
import { act, ask } from "@/shared/lib/act";
import { useLeaveEverywhere } from "../api/security";
import { EmailDialog } from "./EmailDialog";
import { PasswordDialog } from "./PasswordDialog";

/** How the person gets into the account, and where it is open. */
export function Security(props: { email: string }) {
  const { auth } = useAuth();
  const { busy, logout } = useLogout();
  const everywhere = useLeaveEverywhere();
  const [asking, setAsking] = createSignal<"email" | "password" | "sessions">();
  const close = () => setAsking(undefined);
  const leaveAll = () =>
    act(
      ask(
        () => everywhere.mutateAsync(),
        "Não foi possível sair. Tente de novo.",
      ),
    );
  return (
    <>
      <SettingGroup title="Acesso">
        <SettingRow
          icon={<Mail />}
          title="E-mail"
          description="Para trocar, confirme no endereço atual e no novo."
        >
          <Button
            variant="outline"
            aria-label="Alterar e-mail"
            onClick={() => setAsking("email")}
          >
            Alterar…
          </Button>
        </SettingRow>
        <Show when={auth.profile()?.has_password !== false}>
          <SettingRow
            icon={<Key />}
            title="Senha"
            description="Trocar a senha encerra todas as sessões."
          >
            <Button
              variant="outline"
              aria-label="Alterar senha"
              onClick={() => setAsking("password")}
            >
              Alterar…
            </Button>
          </SettingRow>
        </Show>
        <SettingRow
          icon={<LogOut />}
          title="Este navegador"
          description="Os outros aparelhos continuam conectados."
        >
          <Button
            variant="outline"
            aria-label="Sair deste navegador"
            disabled={busy()}
            onClick={logout}
          >
            Sair
          </Button>
        </SettingRow>
        <SettingRow
          icon={<MonitorSmartphone />}
          title="Todos os aparelhos"
          description="Para quando você perdeu um ou não reconhece um acesso."
        >
          <Button
            variant="outline"
            aria-label="Sair de todos os aparelhos"
            onClick={() => setAsking("sessions")}
          >
            Sair…
          </Button>
        </SettingRow>
      </SettingGroup>
      <Show when={asking() === "email"}>
        <EmailDialog email={props.email} close={close} />
      </Show>
      <Show when={asking() === "password"}>
        <PasswordDialog close={close} />
      </Show>
      <AlertModal
        open={asking() === "sessions"}
        onOpenChange={(open) => {
          if (!open) close();
        }}
        variant="destructive"
        icon={
          <span class="grid size-10 place-items-center rounded-lg border border-destructive/30 bg-destructive/10 text-destructive dark:text-destructive-foreground">
            <LogOut class="size-5" aria-hidden="true" />
          </span>
        }
        title="Sair de todos os aparelhos?"
        description="Você sai daqui também e precisa entrar de novo. As chaves dos seus apps continuam funcionando."
        confirmLabel="Sair de todos"
        cancelLabel="Voltar"
        loading={everywhere.result().isPending}
        onConfirm={leaveAll}
      />
    </>
  );
}
