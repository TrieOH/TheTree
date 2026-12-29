import { useAuth } from "@trieoh/identityx-sdk-ts-solid";
import { useQuery } from "@trieoh/front-core-solid";
import type { OrganizationRole } from "@trieoh/payssage-api/schemas";
import { useLocation, useNavigate, useSearch } from "@tanstack/solid-router";
import { createContext, createMemo, useContext } from "solid-js";
import { membersQuery } from "@/features/organizations/api";
import { organizationsQueryOptions, walletsQueryOptions } from "./workspace";
import { pageOf } from "../model/navigation";
import { roleReaches, selectedWallet } from "../model/workspace";

export function createConsoleWorkspace() {
  const { auth } = useAuth();
  const actorId = () => auth.profile()?.id;
  const url = useSearch({ from: "/admin" });
  // Only these two follow the person around: filters stay in their own page.
  const org = createMemo(() => url().org);
  const walletId = createMemo(() => url().wallet);
  const search = () => ({ org: org(), wallet: walletId() });
  const location = useLocation();
  const navigate = useNavigate();
  const organizations = useQuery(() => organizationsQueryOptions(actorId()));
  const wallets = useQuery(() => walletsQueryOptions(actorId(), org()));
  const wallet = () => selectedWallet(wallets().data ?? [], walletId());
  const organization = () =>
    organizations().data?.find((item) => item.id === org());
  const members = useQuery(() => ({
    ...membersQuery(actorId(), org() ?? ""),
    enabled: Boolean(org()),
  }));
  const role = (): OrganizationRole | undefined => {
    if (!org() || organization()?.owner_id === actorId()) return "owner";
    return members().data?.find((m) => m.member_id === actorId())?.role;
  };
  // A page about one thing closes: the other wallet has no such thing.
  const page = () => pageOf(location().pathname)?.id ?? ".";
  return {
    search,
    organizations,
    organization,
    wallets,
    wallet,
    /** Of the organization. There are none in the personal account. */
    members,
    role,
    /** Whether the person may do what asks for this role in the wallet. */
    may: (least: OrganizationRole) => roleReaches(role(), least),
    changeOrganization: (next: string) =>
      next && page() === "/admin/organizations"
        ? navigate({
            to: "/admin/organizations/$organizationId",
            params: { organizationId: next },
            search: { org: next },
          })
        : navigate({ to: page(), search: { org: next || undefined } }),
    changeWallet: (next: string) =>
      navigate({ to: page(), search: { org: org(), wallet: next } }),
  };
}
export const WorkspaceContext =
  createContext<ReturnType<typeof createConsoleWorkspace>>();
export function useConsoleWorkspace() {
  const workspace = useContext(WorkspaceContext);
  if (!workspace) throw new Error("WorkspaceContext missing");
  return workspace;
}
