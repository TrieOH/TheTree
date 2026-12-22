import { assertDataResponse } from "@/shared/lib/api-response";
import { listEmailTemplates } from "@trieoh/identityx-api";
import type { EffectiveEmailTemplate } from "@trieoh/identityx-api/schemas";
import { emailKeys } from "./query-keys";

export { emailKeys };

export function projectEmailTemplatesQueryOptions(projectId: string) {
  return {
    queryKey: emailKeys.project(projectId),
    queryFn: async ({
      signal,
    }: {
      signal: AbortSignal;
    }): Promise<EffectiveEmailTemplate[]> => {
      const result = await listEmailTemplates(projectId, { signal });
      assertDataResponse(result);
      return result.data.items ?? [];
    },
  };
}
