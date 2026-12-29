import { useAuth } from "@trieoh/identityx-sdk-ts-solid";
import { useQuery } from "@trieoh/front-core-solid";
import { Link } from "@tanstack/solid-router";
import Mail from "~icons/lucide/mail";
import { Notice, Notices } from "@/features/admin/shell/Notices";
import { Button, buttonVariants } from "@trieoh/ui-solid";
import { For, Match, Switch } from "solid-js";
import { act, ask } from "@/shared/lib/act";
import { invitationsQuery, useInvitationResponse } from "../api";
import { roles } from "../model/organization";

/** Invitations waiting for an answer. With none, it takes no space. */
export function Invitations() {
  const { auth } = useAuth();
  const verified = () => Boolean(auth.profile()?.verified_at);
  const invitations = useQuery(() =>
    invitationsQuery(auth.profile()?.id, verified()),
  );
  const reply = useInvitationResponse();
  const respond = (id: string, accept: boolean) =>
    act(
      ask(
        () => reply.mutateAsync({ id, accept }),
        () => "Não foi possível responder ao convite.",
      ),
      { done: accept ? "Convite aceito." : "Convite recusado." },
    );
  return (
    <Notices label="Convites recebidos">
      <Switch>
        <Match when={!verified()}>
          <Notice
            icon={<Mail />}
            actions={
              <Link
                class={buttonVariants({ variant: "outline", size: "sm" })}
                to="/auth/verify"
              >
                Verificar e-mail
              </Link>
            }
          >
            Confirme seu e-mail para consultar os convites.
          </Notice>
        </Match>
        <Match when={invitations().isError}>
          <Notice
            icon={<Mail />}
            actions={
              <Button
                size="sm"
                variant="outline"
                onClick={() => void invitations().refetch()}
              >
                Tentar novamente
              </Button>
            }
          >
            Não foi possível carregar os convites.
          </Notice>
        </Match>
        <Match when={invitations().data?.length}>
          <For each={invitations().data}>
            {(invitation) => (
              <Notice
                icon={<Mail />}
                actions={
                  <>
                    <Button
                      size="sm"
                      variant="ghost"
                      disabled={reply.result().isPending}
                      onClick={() => void respond(invitation.id, false)}
                    >
                      Recusar
                    </Button>
                    <Button
                      size="sm"
                      disabled={reply.result().isPending}
                      onClick={() => void respond(invitation.id, true)}
                    >
                      Aceitar
                    </Button>
                  </>
                }
              >
                <strong class="font-semibold">
                  {invitation.organization_name}
                </strong>{" "}
                convidou você como {roles[invitation.role].toLowerCase()}.
              </Notice>
            )}
          </For>
        </Match>
      </Switch>
    </Notices>
  );
}
