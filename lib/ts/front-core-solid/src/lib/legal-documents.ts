import {
  getPlatformLegalDocument,
  getProjectLegalDocument,
} from "@trieoh/identityx-api";
import type { LegalDocument } from "@trieoh/identityx-api/schemas";
import type { SignUpLegalDocument } from "@trieoh/identityx-sdk-ts-solid";
import { useQuery } from "../providers/tanstack-query";

export type LegalLocale = "pt" | "en";
export type LegalKind = LegalDocument["kind"];
export type LegalUrls = Partial<Record<LegalKind, string>>;

const LABELS: Record<LegalKind, Record<LegalLocale, string>> = {
  terms: { pt: "Termos de uso", en: "Terms of Service" },
  privacy_policy: { pt: "Política de Privacidade", en: "Privacy Policy" },
  project_agreement: { pt: "Acordo de Projeto", en: "Project Agreement" },
};

export const legalLabel = (kind: LegalKind, locale: LegalLocale) =>
  LABELS[kind]?.[locale] ?? kind;

/**
 * The text to show for a locale. Every version has Portuguese; another language
 * is optional, and accepting in one the version doesn't have is refused.
 */
export function legalText(
  document: Pick<LegalDocument, "content" | "languages">,
  locale: LegalLocale,
): { language: LegalLocale; content: string } {
  const text = document.languages?.find((item) => item.language === locale);
  return text
    ? { language: locale, content: text.content }
    : { language: "pt", content: document.content };
}

/** The current version, or null when none was published. Without a project, the platform's. */
export async function fetchLegalDocument(
  kind: LegalKind,
  projectId?: string,
  signal?: AbortSignal,
): Promise<LegalDocument | null> {
  try {
    const result =
      projectId && kind !== "project_agreement"
        ? await getProjectLegalDocument(projectId, kind, { signal })
        : await getPlatformLegalDocument(kind, { signal });
    return result.status === 200 ? result.data : null;
  } catch (error) {
    const failure = error as { code?: number; envelope?: { code?: number } };
    if ((failure?.envelope?.code ?? failure?.code) === 404) return null;
    throw error;
  }
}

/** What a new account has to accept, for `ModernAuth`'s `legalDocuments`. */
export function useSignUpDocuments(options: {
  locale: LegalLocale;
  projectId?: string;
  /** Pages with the full documents. */
  urls?: LegalUrls;
}) {
  const query = useQuery(() => ({
    queryKey: ["sign-up-documents", options.projectId ?? "platform"] as const,
    queryFn: ({ signal }: { signal: AbortSignal }) =>
      Promise.all([
        fetchLegalDocument("terms", options.projectId, signal),
        fetchLegalDocument("privacy_policy", options.projectId, signal),
      ]),
  }));

  const documents = (): SignUpLegalDocument[] =>
    (query().data ?? []).flatMap((document) =>
      document
        ? [
            {
              document: document.kind as SignUpLegalDocument["document"],
              version: document.version,
              label: legalLabel(document.kind, options.locale),
              url: options.urls?.[document.kind],
              language: legalText(document, options.locale).language,
            },
          ]
        : [],
    );

  const refresh = async () => {
    await query().refetch();
  };

  const state = (): "loading" | "error" | "ready" =>
    query().isPending ? "loading" : query().isError ? "error" : "ready";
  return { documents, refresh, state };
}
