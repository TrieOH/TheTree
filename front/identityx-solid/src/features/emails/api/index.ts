import {
  change,
  listEmailTemplatesQuery,
  putEmailTemplateMutation,
} from "@gen/queries";
import { appQueryClient } from "@/shared/lib/query-client";
import type { EffectiveEmailTemplate } from "@trieoh/identityx-api/schemas";
import { emailKeys } from "./query-keys";

export { emailKeys };

export function projectEmailTemplatesQueryOptions(projectId: string) {
  return listEmailTemplatesQuery(projectId);
}

export async function saveEmailTemplate(
  projectId: string,
  kind: EffectiveEmailTemplate["kind"],
  fields: Pick<EffectiveEmailTemplate, "subject" | "body">,
) {
  await putEmailTemplateMutation(appQueryClient, {
    update: (_input, saved) => [
      change(listEmailTemplatesQuery(projectId), (items) =>
        items.map((item) => (item.kind === kind ? saved : item)),
      ),
    ],
  }).mutationFn({ projectId, kind, data: fields });
}
