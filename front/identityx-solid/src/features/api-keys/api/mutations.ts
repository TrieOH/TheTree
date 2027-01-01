import { change, createAPIKeyMutation, listAPIKeysQuery } from "@gen/queries";
import type { CreateAPIKeyRequest } from "@trieoh/identityx-api/schemas";
import { appQueryClient } from "@/shared/lib/query-client";

export async function issueProjectApiKey(
  projectId: string,
  input: CreateAPIKeyRequest,
) {
  const created = await createAPIKeyMutation(appQueryClient, {
    update: (_input, saved) =>
      saved.key?.id
        ? [
            change(listAPIKeysQuery(projectId), (items) => [
              saved.key!,
              ...items.filter((item) => item.id !== saved.key!.id),
            ]),
          ]
        : [],
  }).mutationFn({ projectId, data: input });

  if (!created.key?.id) {
    void appQueryClient.invalidateQueries({
      queryKey: listAPIKeysQuery(projectId).queryKey,
      exact: true,
    });
  }
  if (!created.raw_key) throw new Error("The API did not return the new key.");
  return created.raw_key;
}
