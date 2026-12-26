import { Checkbox } from "@trieoh/ui-solid/auth";
import { For, Show } from "solid-js";
import { FormError } from "./FormError";
import { useAuthUI } from "./ui";

/** Whether the API refused the form because of the documents it carried. */
export const legalDocumentsChanged = (failure: { error_id?: string }) =>
  failure.error_id === "legal-version-outdated" ||
  failure.error_id === "legal-acceptance-required";

export interface ConsentDocument {
  document: string;
  version: string;
  label: string;
  url?: string;
}

/** One checkbox per legal document the person has to accept. */
export function LegalConsent(props: {
  documents?: ConsentDocument[];
  accepted: Record<string, boolean>;
  error?: string;
  onToggle: (document: string, checked: boolean) => void;
}) {
  const ui = useAuthUI();
  return (
    <Show when={props.documents?.length}>
      <div>
        <For each={props.documents ?? []}>
          {(doc) => (
            <Checkbox
              variant="plain"
              position="left"
              name={`accept_${doc.document}`}
              checked={Boolean(props.accepted[doc.document + ":" + doc.version])}
              onChange={(checked) => props.onToggle(doc.document + ":" + doc.version, checked)}
              class="min-h-9 text-[13px] pointer-coarse:min-h-11"
              label={
                <span class="font-normal text-muted-foreground">
                  {ui.text.agreeTo}{" "}
                  <Show
                    when={doc.url}
                    fallback={
                      <strong class="font-medium text-foreground">
                        {doc.label}
                      </strong>
                    }
                  >
                    {(url) => (
                      <a
                        href={url()}
                        target="_blank"
                        rel="noreferrer"
                        class="font-medium text-foreground underline underline-offset-4"
                      >
                        {doc.label}
                      </a>
                    )}
                  </Show>{" "}
                  <span class="text-xs whitespace-nowrap tabular-nums">
                    v{doc.version}
                  </span>
                </span>
              }
            />
          )}
        </For>
        <FormError message={props.error} />
      </div>
    </Show>
  );
}
