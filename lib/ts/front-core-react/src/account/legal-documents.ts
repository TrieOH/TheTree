import { useQuery } from "@tanstack/react-query";
import type { AccountRequest } from "@trieoh/front-core/auth/bff/client";

export type LegalKind = "terms" | "privacy_policy";

export type LegalStatus = {
  kind: LegalKind;
  current_version: string;
  needs_acceptance: boolean;
  deadline: string | null;
};

type PublishedDocument = {
  version: string;
  content: string;
  languages?: { language: string; content: string }[];
};

export const legalUrl = (kind: LegalKind) =>
  kind === "terms" ? "/terms" : "/privacy";
export const legalLabel = (kind: LegalKind) =>
  kind === "terms" ? "Terms" : "Privacy policy";
export const legalPath = (projectId: string, kind: LegalKind) =>
  `/projects/${encodeURIComponent(projectId)}/legal-documents/${kind}`;

/** The current version in English when it has one, or null when none was published. */
export async function readLegalDocument(
  request: AccountRequest,
  projectId: string,
  kind: LegalKind,
) {
  const result = await request({
    target: "identityx",
    path: legalPath(projectId, kind),
  });
  if (result.code === 404) return null;
  if (!result.success) throw new Error(result.message);
  const published = result.data as PublishedDocument;
  const english = published.languages?.find((text) => text.language === "en");
  return {
    document: kind,
    label: legalLabel(kind),
    version: published.version,
    language: english ? "en" : "pt",
    url: legalUrl(kind),
    content: english?.content ?? published.content,
  };
}

export function useLegalDocument(
  request: AccountRequest,
  projectId: string,
  kind: LegalKind,
) {
  return useQuery({
    queryKey: ["legal", projectId, kind],
    queryFn: () => readLegalDocument(request, projectId, kind),
    retry: false,
  });
}

/** What a new account has to accept. */
export function useSignUpDocuments(request: AccountRequest, projectId: string) {
  const query = useQuery({
    queryKey: ["legal", projectId],
    queryFn: () =>
      Promise.all([
        readLegalDocument(request, projectId, "terms"),
        readLegalDocument(request, projectId, "privacy_policy"),
      ]),
    retry: false,
  });
  return {
    documents: query.data?.flatMap((document) => document ?? []) ?? [],
    loading: query.isPending,
    error: query.isError,
    refresh: async () => {
      await query.refetch();
    },
  };
}
