import { useQuery, useQueryClient } from "@trieoh/front-core-solid";
import { DirectoryPage } from "@/features/admin/directory/Directory";
import { useAdminShell } from "@/features/admin/shell/AdminShell";
import { organizationKeys, organizationsQueryOptions } from "../api";

export function OrganizationsPage() {
  useAdminShell(() => ({ activeId: "organizations" }));
  const queryClient = useQueryClient();
  const query = useQuery(() => organizationsQueryOptions());

  const reload = () => {
    void queryClient.invalidateQueries({ queryKey: organizationKeys.lists() });
  };

  return <DirectoryPage kind="organization" query={query} reload={reload} />;
}
