import { Button, Dialog } from "@trieoh/ui-solid";
import { Show, createSignal } from "solid-js";
import FileText from "~icons/lucide/file-text";
import { legalLabel, type LegalLocale } from "../lib/legal-documents";
import { LegalConsentForm } from "./legal-consent-form";
import { accountText, fullLocale } from "./text";
import type { LegalAcceptance } from "./use-legal-acceptance";

/** Asks for the acceptance above the app, while the deadline hasn't passed. */
export function LegalNotice(props: {
  locale: LegalLocale;
  legal: LegalAcceptance;
}) {
  const text = () => accountText(props.locale).notice;
  const [reviewing, setReviewing] = createSignal(false);
  const names = () =>
    new Intl.ListFormat(fullLocale(props.locale)).format(
      props.legal.pending().map(({ kind }) => legalLabel(kind, props.locale)),
    );
  const date = (deadline: string) =>
    new Date(deadline).toLocaleDateString(fullLocale(props.locale), {
      dateStyle: "medium",
    });
  return (
    <section
      aria-label={text().label}
      class="border-b border-border bg-card px-4 py-2.5 text-[13px] text-foreground sm:px-6"
    >
      <div class="flex items-center gap-3">
        <FileText
          class="size-4.5 shrink-0 text-muted-foreground"
          aria-hidden="true"
        />
        <p class="min-w-0 flex-1 leading-snug">
          <span class="font-medium max-sm:block sm:after:mx-1 sm:after:content-['·']">
            {text().title}
          </span>{" "}
          <span class="text-muted-foreground">
            {names()}.
            <Show when={props.legal.pending()[0]?.deadline}>
              {(deadline) => (
                <>
                  {" "}
                  {text().before}{" "}
                  <time datetime={deadline()} class="whitespace-nowrap">
                    {date(deadline())}
                  </time>
                  .
                </>
              )}
            </Show>
          </span>
        </p>
        <Button
          size="sm"
          class="shrink-0"
          aria-haspopup="dialog"
          onClick={() => setReviewing(true)}
        >
          {text().review}
        </Button>
      </div>
      <Dialog
        open={reviewing()}
        size="sm"
        preventClose={props.legal.accepting()}
        onOpenChange={setReviewing}
        title={text().reviewTitle}
        description={text().reviewDescription}
      >
        <LegalConsentForm locale={props.locale} legal={props.legal} />
      </Dialog>
    </section>
  );
}
