import { assertDataResponse } from "@/shared/lib/api-response";
import {
  getPlatformLegalDocument,
  getProjectLegalDocument,
  getProjectLegalDraft,
  getProjectLegalStats,
  listPlatformLegalDocumentVersions,
  listProjectLegalAcceptances,
  listProjectLegalDocumentVersions,
} from "@trieoh/identityx-api";
import type {
  LegalAcceptance,
  LegalDocument,
  LegalDocumentVersion,
  LegalDraft,
  LegalStats,
} from "@trieoh/identityx-api/schemas";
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

export function platformLegalDocumentQueryOptions(kind: PlatformLegalKind) {
  return {
    queryKey: legalKeys.platform(kind),
    queryFn: async ({
      signal,
    }: {
      signal: AbortSignal;
    }): Promise<LegalDocument | null> => {
      try {
        const res = await getPlatformLegalDocument(kind, { signal });
        return res.status === 200 ? res.data : null;
      } catch (err) {
        if (httpStatus(err) === 404) return null;
        throw err;
      }
    },
  };
}

export function platformLegalVersionsQueryOptions(kind: PlatformLegalKind) {
  return {
    queryKey: legalKeys.platformVersions(kind),
    queryFn: async ({
      signal,
    }: {
      signal: AbortSignal;
    }): Promise<LegalDocumentVersion[]> => {
      try {
        const res = await listPlatformLegalDocumentVersions(kind, { signal });
        return res.status === 200 ? res.data.items : [];
      } catch (err) {
        if (httpStatus(err) === 404) return [];
        throw err;
      }
    },
  };
}

export function projectLegalDocumentQueryOptions(
  projectId: string,
  kind: ProjectLegalKind,
) {
  return {
    queryKey: legalKeys.document(projectId, kind),
    queryFn: async ({
      signal,
    }: {
      signal: AbortSignal;
    }): Promise<LegalDocument | null> => {
      try {
        const res = await getProjectLegalDocument(projectId, kind, { signal });
        if (res.status === 200) return res.data;
        return null;
      } catch (err) {
        if (httpStatus(err) === 404) return null;
        throw err;
      }
    },
  };
}

export function projectTosQueryOptions(projectId: string) {
  return projectLegalDocumentQueryOptions(projectId, "terms");
}

export function projectLegalVersionsQueryOptions(
  projectId: string,
  kind: ProjectLegalKind,
) {
  return {
    queryKey: legalKeys.versions(projectId, kind),
    queryFn: async ({
      signal,
    }: {
      signal: AbortSignal;
    }): Promise<LegalDocumentVersion[]> => {
      try {
        const res = await listProjectLegalDocumentVersions(projectId, kind, {
          signal,
        });
        assertDataResponse(res);
        return res.data.items;
      } catch (err) {
        if (httpStatus(err) === 404) return [];
        throw err;
      }
    },
  };
}

export function projectLegalDraftQueryOptions(
  projectId: string,
  kind: ProjectLegalKind,
) {
  return {
    queryKey: legalKeys.draft(projectId, kind),
    queryFn: async ({
      signal,
    }: {
      signal: AbortSignal;
    }): Promise<LegalDraft | null> => {
      try {
        const res = await getProjectLegalDraft(projectId, kind, { signal });
        if (res.status === 200) return res.data;
        return null;
      } catch (err) {
        if (httpStatus(err) === 404) return null;
        throw err;
      }
    },
  };
}

export function projectLegalStatsQueryOptions(
  projectId: string,
  kind: ProjectLegalKind,
) {
  return {
    queryKey: legalKeys.stats(projectId, kind),
    queryFn: async ({
      signal,
    }: {
      signal: AbortSignal;
    }): Promise<LegalStats | null> => {
      try {
        const res = await getProjectLegalStats(projectId, kind, { signal });
        if (res.status === 200) return res.data;
        return null;
      } catch (err) {
        if (httpStatus(err) === 404) return null;
        throw err;
      }
    },
  };
}

export function projectLegalAcceptancesQueryOptions(
  projectId: string,
  kind: ProjectLegalKind,
) {
  return {
    queryKey: legalKeys.acceptances(projectId, kind),
    queryFn: async ({
      signal,
    }: {
      signal: AbortSignal;
    }): Promise<LegalAcceptance[]> => {
      try {
        const res = await listProjectLegalAcceptances(projectId, kind, {
          signal,
        });
        assertDataResponse(res);
        return res.data.items;
      } catch (err) {
        if (httpStatus(err) === 404) return [];
        throw err;
      }
    },
  };
}
