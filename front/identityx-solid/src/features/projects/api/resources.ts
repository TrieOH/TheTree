import {
  getProjectProfileSchema,
  listEmailTemplates,
} from "@trieoh/identityx-api";
import { date } from "@/features/admin/shell/Records";
import { httpStatus } from "@/features/admin/shell/errors";

export interface Resource {
  name: string;
  detail: string;
  status: string;
  content?: string;
}

const resourceLoaders: Record<
  string,
  (id: string, signal: AbortSignal) => Promise<Resource[]>
> = {
  emails: async (id, signal) => {
    const result = await listEmailTemplates(id, { signal });
    if (result.status !== 200) throw result;
    return (result.data.items ?? []).map((item) => ({
      name: item.kind.replaceAll("_", " "),
      detail: item.subject,
      status: item.source,
      content: item.body,
    }));
  },
  profiles: async (id, signal) => {
    const result = await getProjectProfileSchema(id, { signal });
    if (result.status !== 200) throw result;
    const item = result.data;
    return [
      {
        name: "Schema v" + item.version,
        detail: date(item.updated_at),
        status: item.active ? "Active" : "Inactive",
        content: JSON.stringify(item.schema, null, 2),
      },
    ];
  },
};

export async function loadResources(
  id: string,
  section: string,
  signal: AbortSignal,
): Promise<Resource[]> {
  try {
    const loader = resourceLoaders[section];
    if (!loader) throw new Error("Unknown project section");
    return await loader(id, signal);
  } catch (error) {
    const status = httpStatus(error);
    if (section === "profiles" && status === 404) return [];
    throw error;
  }
}
