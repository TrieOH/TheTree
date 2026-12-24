import { assertDataResponse } from "@/shared/lib/api-response";
import { getProjectTos, listTosAcceptances } from "@trieoh/identityx-api";
import type { ProjectTos, TosAcceptance } from "@trieoh/identityx-api/schemas";
import { httpStatus } from "@/features/admin/shell/errors";
import { tosKeys } from "./query-keys";

export { tosKeys };

export function projectTosQueryOptions(projectId: string) {
  return {
    queryKey: tosKeys.project(projectId),
    queryFn: async ({
      signal,
    }: {
      signal: AbortSignal;
    }): Promise<ProjectTos | null> => {
      try {
        const res = await getProjectTos(projectId, { signal });
        if (res.status === 200) return res.data;
        return null;
      } catch (err) {
        if (httpStatus(err) === 404) return null;
        throw err;
      }
    },
  };
}

export function projectTosAcceptancesQueryOptions(projectId: string) {
  return {
    queryKey: tosKeys.acceptances(projectId),
    queryFn: async ({
      signal,
    }: {
      signal: AbortSignal;
    }): Promise<TosAcceptance[]> => {
      const res = await listTosAcceptances(projectId, { signal });
      assertDataResponse(res);
      return res.data.items;
    },
  };
}
