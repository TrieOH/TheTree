import {
  AuthUIProvider,
  ModernSetPassword,
  useAuthUI,
} from "@trieoh/identityx-sdk-ts-solid";
import { Toaster, toast } from "@trieoh/ui-solid";
import type { LegalLocale } from "../lib/legal-documents";
import type { GatePage } from "./gate-page";
import { fullLocale } from "./text";
import type { LegalAcceptance } from "./use-legal-acceptance";

type SetPasswordProps = {
  locale: LegalLocale;
  legal: LegalAcceptance;
  page: GatePage;
  onSaved: () => void;
  onSignOut: () => void;
  onFailed?: (message: string, trace?: string[]) => void;
};

/** Replaces the app while the account has no password. */
export function SetPassword(props: SetPasswordProps) {
  return (
    <AuthUIProvider locale={fullLocale(props.locale)}>
      <Form {...props} />
      <Toaster />
    </AuthUIProvider>
  );
}

function Form(props: SetPasswordProps) {
  const ui = useAuthUI();
  return (
    <props.page
      title={ui.text.setPasswordTitle}
      description={ui.text.setPasswordDescription}
    >
      <ModernSetPassword
        legalDocuments={props.legal.signUpDocuments()}
        onVersionOutdated={props.legal.reload}
        onSuccess={() => props.onSaved()}
        onSignOut={() => props.onSignOut()}
        onFailed={(message, trace) =>
          (props.onFailed ?? ((reason) => void toast.error(reason)))(
            message,
            trace,
          )
        }
      />
    </props.page>
  );
}
