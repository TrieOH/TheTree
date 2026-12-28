import { useAuth } from "@trieoh/identityx-sdk-ts-solid";
import { useQuery } from "@trieoh/front-core-solid";
import { useSearch, useNavigate } from "@tanstack/solid-router";
import { createContext, useContext } from "solid-js";
import { organizationsQueryOptions, walletsQueryOptions } from "./workspace";
import { selectedWallet } from "../model/workspace";

export function createConsoleWorkspace() {
  const { auth } = useAuth();
  const actorId = () => auth.profile()?.id;
  const search = useSearch({ from: "/admin" });
  const navigate = useNavigate({ from: "/admin" });
  const organizations = useQuery(() => organizationsQueryOptions(actorId()));
  const wallets = useQuery(() => walletsQueryOptions(actorId(), search().org));
  const wallet = () => selectedWallet(wallets().data ?? [], search().wallet);
  const organization = () =>
    organizations().data?.find((item) => item.id === search().org);
  return {
    search,
    organizations,
    organization,
    wallets,
    wallet,
    changeOrganization: (org: string) =>
      navigate({ to: ".", search: { org: org || undefined } }),
    changeWallet: (wallet: string) =>
      navigate({ to: "/admin", search: { org: search().org, wallet } }),
  };
}
export const WorkspaceContext =
  createContext<ReturnType<typeof createConsoleWorkspace>>();
export function useConsoleWorkspace() {
  const workspace = useContext(WorkspaceContext);
  if (!workspace) throw new Error("WorkspaceContext missing");
  return workspace;
}
