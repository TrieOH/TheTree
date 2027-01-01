import {
  getPlatformLegalDocumentQuery,
  getProjectLegalDocumentQuery,
  getProjectLegalDraftQuery,
  getProjectLegalStatsQuery,
  listPlatformLegalDocumentVersionsQuery,
  listProjectLegalAcceptancesQuery,
  listProjectLegalDocumentVersionsQuery,
} from "@gen/queries";

export type ProjectLegalKind = "terms" | "privacy_policy";
export type PlatformLegalKind = "terms" | "privacy_policy" | "project_agreement";

export const legalKeys = {
  platform: (kind: PlatformLegalKind) =>
    getPlatformLegalDocumentQuery(kind).queryKey,
  platformVersions: (kind: PlatformLegalKind) =>
    listPlatformLegalDocumentVersionsQuery(kind).queryKey,
  document: (projectId: string, kind: ProjectLegalKind) =>
    getProjectLegalDocumentQuery(projectId, kind).queryKey,
  versions: (projectId: string, kind: ProjectLegalKind) =>
    listProjectLegalDocumentVersionsQuery(projectId, kind).queryKey,
  draft: (projectId: string, kind: ProjectLegalKind) =>
    getProjectLegalDraftQuery(projectId, kind).queryKey,
  stats: (projectId: string, kind: ProjectLegalKind) =>
    getProjectLegalStatsQuery(projectId, kind).queryKey,
  acceptances: (projectId: string, kind: ProjectLegalKind) =>
    listProjectLegalAcceptancesQuery(projectId, kind).queryKey,
};

export const tosKeys = legalKeys;
