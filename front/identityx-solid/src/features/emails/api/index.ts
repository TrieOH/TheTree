import { assertDataResponse } from "@/shared/lib/api-response";
import { appQueryClient } from "@/shared/lib/query-client";
import { listEmailTemplates, putEmailTemplate } from "@trieoh/identityx-api";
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

export async function saveEmailTemplate(
  projectId: string,
  kind: EffectiveEmailTemplate["kind"],
  fields: Pick<EffectiveEmailTemplate, "subject" | "body">,
) {
  const result = await putEmailTemplate(projectId, kind, fields);
  assertDataResponse(result);
  const key = emailKeys.project(projectId);
  await appQueryClient.cancelQueries({ queryKey: key, exact: true });
  appQueryClient.setQueryData<EffectiveEmailTemplate[]>(key, (items) =>
    items?.map((item) => (item.kind === kind ? result.data : item)) ?? [result.data],
  );
}
