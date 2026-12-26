import {
  blockText,
  clearBlock,
  type IdentityProblem,
} from "@trieoh/front-core/auth/bff/client";
import { AuthUIProvider, useAuth } from "@trieoh/identityx-sdk-ts-solid";
import { Button, Card, Link } from "@trieoh/ui-solid";
import { Show, type ParentProps } from "solid-js";
import type { LegalLocale } from "../lib/legal-documents";
import { AccountLinks } from "./account-actions";
import type { GatePage } from "./gate-page";
import { accountText, fullLocale } from "./text";

function Detail(props: ParentProps<{ label: string }>) {
  return (
    <div class="space-y-0.5 px-4 py-3">
      <dt class="text-xs text-muted-foreground">{props.label}</dt>
      <dd class="text-sm wrap-anywhere">{props.children}</dd>
    </div>
  );
}

export function BlockedAccount(props: {
  problem: IdentityProblem;
  locale: LegalLocale;
  page: GatePage;
  onSignOut?: () => void;
}) {
  const { auth } = useAuth();
  const text = () => accountText(props.locale);
  const why = () => blockText(props.problem, props.locale);

  async function leave() {
    if (props.problem.error_id !== "sign-ups-closed")
      await auth.logout({ forceLogout: true });
    clearBlock();
    (props.onSignOut ?? (() => location.replace("/auth")))();
  }

  function closed() {
    clearBlock();
    (props.onSignOut ?? (() => location.replace("/")))();
  }

  return (
    <AuthUIProvider locale={fullLocale(props.locale)}>
      <props.page title={why().title} description={why().description}>
        <Show when={props.problem.reason || props.problem.contact_email}>
          <Card class="mb-6">
            <dl class="divide-y divide-border">
              <Show when={props.problem.reason}>
                {(reason) => (
                  <Detail label={text().blocked.reason}>{reason()}</Detail>
                )}
              </Show>
              <Show when={props.problem.contact_email}>
                {(email) => (
                  <Detail label={text().blocked.contact}>
                    <Link
                      href={`mailto:${email()}`}
                      class="font-medium text-foreground underline"
                    >
                      {email()}
                    </Link>
                  </Detail>
                )}
              </Show>
            </dl>
          </Card>
        </Show>
        <Button size="lg" class="w-full" onClick={() => void leave()}>
          {text().backToSignIn}
        </Button>
        <Show when={props.problem.data_access_token}>
          {(token) => (
            <AccountLinks
              locale={props.locale}
              token={token()}
              onClosed={closed}
            />
          )}
        </Show>
      </props.page>
    </AuthUIProvider>
  );
}
