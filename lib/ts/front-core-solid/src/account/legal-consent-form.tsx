import {
  AuthUIProvider,
  LegalConsent,
  useAuthUI,
} from "@trieoh/identityx-sdk-ts-solid";
import { Button } from "@trieoh/ui-solid";
import { createSignal } from "solid-js";
import { legalLabel, type LegalLocale } from "../lib/legal-documents";
import { accountText, fullLocale } from "./text";
import type { LegalAcceptance } from "./use-legal-acceptance";

type LegalConsentFormProps = { locale: LegalLocale; legal: LegalAcceptance };

/** One box per pending document, as on sign-up, and one button that records them. */
export function LegalConsentForm(props: LegalConsentFormProps) {
  return (
    <AuthUIProvider locale={fullLocale(props.locale)}>
      <Form {...props} />
    </AuthUIProvider>
  );
}

function Form(props: LegalConsentFormProps) {
  const ui = useAuthUI();
  const text = () => accountText(props.locale).document;
  const [ticked, setTicked] = createSignal<Record<string, boolean>>({});
  const [error, setError] = createSignal("");
  const documents = () =>
    props.legal.pending().map((status) => ({
      status,
      document: status.kind,
      version: status.current_version,
      label: legalLabel(status.kind, props.locale),
      url: props.legal.urlOf(status.kind),
    }));

  function submit(event: SubmitEvent) {
    event.preventDefault();
    if (props.legal.accepting()) return;
    const asked = documents();
    const missing = asked.find(
      (item) => !ticked()[`${item.document}:${item.version}`],
    );
    setError(missing ? `${ui.text.acceptDocument} ${missing.label}.` : "");
    if (!missing) void props.legal.accept(asked.map((item) => item.status));
  }

  return (
    <form onSubmit={submit} class="space-y-5">
      <LegalConsent
        documents={documents()}
        accepted={ticked()}
        error={error()}
        onToggle={(document, checked) => {
          setError("");
          setTicked((boxes) => ({ ...boxes, [document]: checked }));
        }}
      />
      <Button
        type="submit"
        size="lg"
        class="w-full"
        disabled={props.legal.accepting()}
      >
        {props.legal.accepting() ? text().accepting : text().accept}
      </Button>
    </form>
  );
}
