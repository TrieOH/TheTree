import { createServerFn } from "@tanstack/react-start";
import { identityXAccessClient as accessClient } from "#/shared/lib/api/identityx-access.server";
import type { ApiKeyCreateI } from "../model";

export const createApiKeyServerFn = createServerFn({ method: "POST" })
  .validator(
    (data: { projectId: string; subjectId?: string; payload: ApiKeyCreateI }) =>
      data,
  )
  .handler(async ({ data }) => {
    const response = await accessClient.apiKeys.create(data.projectId, {
      ...data.payload,
      // IdentityX no longer reads this; the published access SDK (0.1.x)
      // still requires it. Drop once the catalog is on 0.2.0.
      capabilities: [],
      ...(data.subjectId ? { subject_id: data.subjectId } : {}),
      env: "production",
    });

    if (!response.success) {
      throw response;
    }

    return response.data;
  });
