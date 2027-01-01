import {
  Button,
  Markdown,
  PageHeader,
  Skeleton,
  StatusPage,
} from "@trieoh/ui-solid";
import { Show } from "solid-js";
import FileText from "~icons/lucide/file-text";
import RefreshCw from "~icons/lucide/refresh-cw";
import {
  fetchLegalDocument,
  legalLabel,
  legalText,
  type LegalLocale,
} from "../lib/legal-documents";
import { useQuery } from "../providers/tanstack-query";
import { accountText } from "./text";

/** What a document page shows while there is no document to read. */
export function LegalDocumentState(props: {
  locale: LegalLocale;
  loading: boolean;
  failed: boolean;
  retry: () => void;
}) {
  const text = () => accountText(props.locale).document;
  return (
    <Show
      when={!props.loading}
      fallback={
        <div role="status" class="space-y-4 py-6">
          <span class="sr-only">{text().loading}</span>
          <Skeleton class="h-10 w-2/3" />
          <Skeleton class="h-5 w-full" />
          <Skeleton class="h-5 w-5/6" />
          <Skeleton class="h-5 w-3/4" />
        </div>
      }
    >
      <StatusPage
        icon={<FileText />}
        title={props.failed ? text().failed : text().unpublished}
        description={props.failed ? text().failedHint : undefined}
        actions={
          props.failed && (
            <Button onClick={props.retry}>
              <RefreshCw class="size-3.5" aria-hidden="true" />
              {text().retry}
            </Button>
          )
        }
      />
    </Show>
  );
}

export function LegalPage(props: {
  kind: "terms" | "privacy_policy";
  projectId: string;
  locale?: LegalLocale;
}) {
  const locale = () => props.locale ?? "en";
  const query = useQuery(() => ({
    queryKey: ["legal", props.projectId, props.kind],
    queryFn: () => fetchLegalDocument(props.kind, props.projectId),
  }));
  return (
    <main class="mx-auto max-w-3xl px-4 py-8 sm:px-8 sm:py-12">
      <Show
        when={query().data}
        fallback={
          <LegalDocumentState
            locale={locale()}
            loading={query().isPending}
            failed={query().isError}
            retry={() => void query().refetch()}
          />
        }
      >
        {(document) => (
          <>
            <PageHeader
              title={legalLabel(props.kind, locale())}
              description={`${accountText(locale()).document.version} ${document().version}`}
            />
            <Markdown source={legalText(document(), locale()).content} />
          </>
        )}
      </Show>
    </main>
  );
}
