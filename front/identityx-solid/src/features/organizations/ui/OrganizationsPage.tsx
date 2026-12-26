import { useQuery, useQueryClient } from "@trieoh/front-core-solid";
import { Directory } from "@/features/admin/directory/Directory";
import { Panel } from "@/features/admin/shell/Panel";
import { organizationKeys, organizationsQueryOptions } from "../api";

export function OrganizationsPage() {
  const queryClient = useQueryClient();
  const query = useQuery(() => organizationsQueryOptions());

  const reload = () => {
    void queryClient.invalidateQueries({ queryKey: organizationKeys.lists() });
  };

  return (
    <Panel query={query} what="your organizations">
      {(items) => (
        <Directory kind="organization" items={items()} reload={reload} />
      )}
    </Panel>
  );
}
