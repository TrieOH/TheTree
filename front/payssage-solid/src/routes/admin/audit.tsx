import { createFileRoute } from "@tanstack/solid-router";
import { walletDeps, walletLoader } from "@/features/admin/api/prefetch";
import { auditQuery } from "@/features/audit/api";
import { auditFilters, auditPageSearch } from "@/features/audit/model/audit";
import { Audit } from "@/features/audit/ui/Audit";

export const Route = createFileRoute("/admin/audit")({
  validateSearch: auditPageSearch,
  loaderDeps: walletDeps,
  loader: ({ context, deps, location }) => {
    const search = auditPageSearch.parse(location.search);
    return walletLoader((actorId, wallet) =>
      search.view
        ? []
        : [
            auditQuery(
              actorId,
              { kind: "wallet", id: wallet.id },
              auditFilters(search),
            ),
          ],
    )({ context, deps });
  },
  component: Audit,
});
