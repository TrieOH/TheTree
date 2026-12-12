import { useQuery, useQueryClient } from "@trieoh/front-core-solid";
import { Directory } from "@/features/admin/directory/Directory";
import { useAdminShell } from "@/features/admin/shell/AdminShell";
import { Panel } from "@/features/admin/shell/Panel";
import { organizationKeys, organizationsQueryOptions } from "../api";

export function OrganizationsPage() {
  useAdminShell(() => ({ activeId: "organizations" }));
  const queryClient = useQueryClient();
  const query = useQuery(() => organizationsQueryOptions());

  const reload = () => {
    void queryClient.invalidateQueries({ queryKey: organizationKeys.lists() });
  };

  return (
    <Panel query={query}>
      {(items) => (
        <Directory kind="organization" items={items()} reload={reload} />
      )}
    </Panel>
  );
}
