import { Link } from "@tanstack/solid-router";
import { resolveStorageUrl } from "@trieoh/front-core/storage/url";
import { useAuth } from "@trieoh/identityx-sdk-ts-solid";
import { Avatar, Button, buttonVariants } from "@trieoh/ui-solid";
import { createSignal, Show } from "solid-js";
import BadgeCheck from "~icons/lucide/badge-check";
import Building from "~icons/lucide/building-2";
import Download from "~icons/lucide/download";
import MailWarning from "~icons/lucide/mail-warning";
import RotateCw from "~icons/lucide/rotate-cw";
import ScrollText from "~icons/lucide/scroll-text";
import UserPen from "~icons/lucide/user-pen";
import { pageWidth } from "@/features/admin/shell/AdminPage";
import { Notice, Notices } from "@/features/admin/shell/Notices";
import { PageBand } from "@/features/admin/shell/PageBand";
import { SettingGroup } from "@/features/admin/shell/SettingGroup";
import { SettingRow } from "@/features/admin/shell/SettingRow";
import { act, ask } from "@/shared/lib/act";
import { useAccountProfile } from "../api/profile";
import { useDataExport } from "../api/security";
import { CloseAccount } from "./CloseAccount";
import { ProfileEditor } from "./ProfileEditor";
import { Security } from "./Security";

/** What the person can see of what they have and did here. */
function OwnThings() {
  const exporting = useDataExport();
  const download = () =>
    act(
      ask(
        () => exporting.mutateAsync(),
        () => "Não foi possível exportar os dados. Tente de novo.",
      ),
    );
  return (
    <SettingGroup title="Seus dados">
      <SettingRow
        icon={<Building />}
        title="Organizações"
        description="Suas equipes e os convites que você recebeu."
      >
        <Link
          to="/admin/organizations"
          aria-label="Ver organizações"
          class={buttonVariants({ variant: "outline" })}
        >
          Ver
        </Link>
      </SettingRow>
      <SettingRow
        icon={<ScrollText />}
        title="Atividade"
        description="O que você fez no Payssage, em qualquer carteira."
      >
        <Link
          to="/admin/audit"
          search={{ view: "me" }}
          aria-label="Ver atividade"
          class={buttonVariants({ variant: "outline" })}
        >
          Ver
        </Link>
      </SettingRow>
      <SettingRow
        icon={<Download />}
        title="Dados pessoais"
        description="Uma cópia dos dados da sua conta, em JSON."
      >
        <Button
          variant="outline"
          aria-label="Baixar dados pessoais"
          disabled={exporting.result().isPending}
          onClick={() => void download()}
        >
          {exporting.result().isPending ? "Baixando…" : "Baixar"}
        </Button>
      </SettingRow>
    </SettingGroup>
  );
}

export function AccountPage() {
  const { auth } = useAuth();
  const account = useAccountProfile();
  const [editing, setEditing] = createSignal(false);
  return (
    <Show when={auth.profile()}>
      {(profile) => {
        const email = () => profile().email || "Minha conta";
        const verified = () => Boolean(profile().verified_at);
        return (
          <>
            <PageBand
              title={account.name() || email()}
              id={profile().id}
              copyLabel="Copiar ID da conta"
              mark={
                <Avatar
                  name={account.name() || email()}
                  src={
                    resolveStorageUrl(account.query().data?.pfp_url) ||
                    undefined
                  }
                  class="size-14 rounded-full border-accent/20 bg-accent/12 font-heading text-lg text-ink sm:size-16"
                />
              }
              art={{ id: profile().id, sandbox: false }}
              actions={
                <Show
                  when={!account.query().isError}
                  fallback={
                    <Button
                      variant="outline"
                      class="bg-card"
                      disabled={account.query().isFetching}
                      onClick={() => void account.query().refetch()}
                    >
                      <RotateCw class="size-4" />
                      Carregar perfil de novo
                    </Button>
                  }
                >
                  <Button
                    variant="outline"
                    class="bg-card"
                    disabled={!account.query().data}
                    onClick={() => setEditing(true)}
                  >
                    <UserPen class="size-4" />
                    Editar perfil
                  </Button>
                </Show>
              }
            >
              <Show when={account.name()}>
                <span class="min-w-0 truncate" title={email()}>
                  {email()}
                </span>
              </Show>
              <span class="inline-flex items-center gap-1.5">
                {verified() ? (
                  <BadgeCheck class="size-4 text-success" aria-hidden="true" />
                ) : (
                  <MailWarning class="size-4 text-ink" aria-hidden="true" />
                )}
                {verified() ? "E-mail verificado" : "Verificação pendente"}
              </span>
            </PageBand>
            <Show when={editing()}>
              <ProfileEditor
                profile={account}
                email={email()}
                close={() => setEditing(false)}
              />
            </Show>
            <div class={pageWidth + " py-6 sm:py-8"}>
              <Show when={!verified()}>
                <Notices label="Verificação do e-mail">
                  <Notice
                    icon={<MailWarning />}
                    actions={
                      <Link
                        to="/auth/verify"
                        class={buttonVariants({ size: "sm" })}
                      >
                        Verificar e-mail
                      </Link>
                    }
                  >
                    <strong class="font-medium">Confirme seu e-mail</strong>{" "}
                    para aceitar convites de organizações.
                  </Notice>
                </Notices>
              </Show>
              <div class="grid items-start gap-6 lg:grid-cols-2">
                <Security email={email()} />
                <div class="grid gap-3">
                  <OwnThings />
                  <Show when={profile().email}>
                    {(address) => <CloseAccount email={address()} />}
                  </Show>
                </div>
              </div>
            </div>
          </>
        );
      }}
    </Show>
  );
}
