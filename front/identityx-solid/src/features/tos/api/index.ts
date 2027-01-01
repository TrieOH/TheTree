import {
  getPlatformLegalDocumentQuery,
  getProjectLegalDocumentQuery,
  getProjectLegalDraftQuery,
  getProjectLegalStatsQuery,
  listPlatformLegalDocumentVersionsQuery,
  listProjectLegalAcceptancesQuery,
  listProjectLegalDocumentVersionsQuery,
} from "@gen/queries";
import { httpStatus } from "@/features/admin/shell/errors";
import {
  legalKeys,
  type PlatformLegalKind,
  type ProjectLegalKind,
} from "./query-keys";

export {
  legalKeys,
  legalKeys as tosKeys,
  type PlatformLegalKind,
  type ProjectLegalKind,
};

function onNotFound<T, F>(
  query: {
    readonly queryKey: readonly unknown[];
    readonly queryFn: (context?: { signal?: AbortSignal }) => Promise<T>;
  },
  fallback: F,
) {
  return {
    queryKey: query.queryKey,
    queryFn: async ({ signal }: { signal: AbortSignal }): Promise<T | F> => {
      try {
        const data = await query.queryFn({ signal });
        if (
          data === undefined ||
          (typeof data === "object" &&
            data !== null &&
            !Array.isArray(data) &&
            Object.keys(data).length === 0)
        ) {
          return fallback;
        }
        return data;
      } catch (err) {
        if (httpStatus(err) === 404) return fallback;
        throw err;
      }
    },
  };
}

export function platformLegalDocumentQueryOptions(kind: PlatformLegalKind) {
  return onNotFound(getPlatformLegalDocumentQuery(kind), null);
}

export function platformLegalVersionsQueryOptions(kind: PlatformLegalKind) {
  return onNotFound(listPlatformLegalDocumentVersionsQuery(kind), []);
}

export function projectLegalDocumentQueryOptions(
  projectId: string,
  kind: ProjectLegalKind,
) {
  return onNotFound(getProjectLegalDocumentQuery(projectId, kind), null);
}

export function projectTosQueryOptions(projectId: string) {
  return projectLegalDocumentQueryOptions(projectId, "terms");
}

export function projectLegalVersionsQueryOptions(
  projectId: string,
  kind: ProjectLegalKind,
) {
  return onNotFound(listProjectLegalDocumentVersionsQuery(projectId, kind), []);
}

export function projectLegalDraftQueryOptions(
  projectId: string,
  kind: ProjectLegalKind,
) {
  return onNotFound(getProjectLegalDraftQuery(projectId, kind), null);
}

export function projectLegalStatsQueryOptions(
  projectId: string,
  kind: ProjectLegalKind,
) {
  return onNotFound(getProjectLegalStatsQuery(projectId, kind), null);
}

export function projectLegalAcceptancesQueryOptions(
  projectId: string,
  kind: ProjectLegalKind,
) {
  return onNotFound(listProjectLegalAcceptancesQuery(projectId, kind), []);
}
