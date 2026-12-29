import { createFileRoute, redirect } from "@tanstack/solid-router";
import { Show } from "solid-js";
import { actorOf, warm } from "@/features/admin/api/prefetch";
import {
  membersQuery,
  openInvitationsQuery,
} from "@/features/organizations/api";
import { organizationSearch } from "@/features/organizations/model/organization";
import { OrganizationPage } from "@/features/organizations/ui/OrganizationPage";

export const Route = createFileRoute("/admin/organizations_/$organizationId")({
  validateSearch: organizationSearch,
  // The header and the permissions follow the one in the search.
  beforeLoad: ({ params, search }) => {
    if (search.org !== params.organizationId)
      throw redirect({
        to: "/admin/organizations/$organizationId",
        params,
        search: { tab: search.tab, org: params.organizationId },
        replace: true,
      });
  },
  loader: ({ context, params }) => {
    const actorId = actorOf(context);
    warm([
      membersQuery(actorId, params.organizationId),
      openInvitationsQuery(actorId, params.organizationId),
    ]);
  },
  component: () => {
    const params = Route.useParams();
    return (
      <Show when={params().organizationId} keyed>
        {(id) => <OrganizationPage id={id} />}
      </Show>
    );
  },
});
