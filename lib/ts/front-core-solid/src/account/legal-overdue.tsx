import { AuthUIProvider, useAuth } from "@trieoh/identityx-sdk-ts-solid";
import { Button, Toaster } from "@trieoh/ui-solid";
import { Show } from "solid-js";
import type { LegalLocale } from "../lib/legal-documents";
import { AccountLinks } from "./account-actions";
import type { GatePage } from "./gate-page";
import { LegalConsentForm } from "./legal-consent-form";
import { accountText, fullLocale } from "./text";
import type { LegalAcceptance } from "./use-legal-acceptance";

/** Replaces the app once the deadline to accept the documents has passed. */
export function LegalOverdue(props: {
  locale: LegalLocale;
  legal: LegalAcceptance;
  page: GatePage;
  onSignOut: () => void;
}) {
  const { auth } = useAuth();
  const text = () => accountText(props.locale);

  async function leave() {
    await auth.logout({ forceLogout: true });
    props.onSignOut();
  }

  return (
    <AuthUIProvider locale={fullLocale(props.locale)}>
      <props.page
        title={text().overdue.title}
        description={text().overdue.description}
      >
        <Show
          when={props.legal.pending().length}
          fallback={
            <Button
              size="lg"
              class="w-full"
              onClick={() => void props.legal.reload()}
            >
              {text().overdue.reload}
            </Button>
          }
        >
          <LegalConsentForm locale={props.locale} legal={props.legal} />
        </Show>
        <Button
          variant="outline"
          size="lg"
          class="mt-2 w-full"
          onClick={() => void leave()}
        >
          {text().signOut}
        </Button>
        <AccountLinks locale={props.locale} onClosed={leave} />
      </props.page>
      <Toaster />
    </AuthUIProvider>
  );
}
