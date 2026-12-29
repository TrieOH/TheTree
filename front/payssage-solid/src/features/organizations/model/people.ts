import type {
  OrganizationMember,
  OrganizationRole,
} from "@trieoh/payssage-api/schemas";
import { shortId } from "@/shared/lib/text";

/** Asks the Worker, and not the API, which only has the IDs of the team. */
export const PEOPLE_PATH = "/organizations/people";

/** What IdentityX has of someone. */
export interface Account {
  id: string;
  name?: string;
  email?: string;
  photo?: string;
}
export interface Person extends Account {
  role: OrganizationRole;
}

/** What to call someone: the least we have is the ID. */
export const personName = ({ id, name, email }: Account) =>
  name ?? email ?? shortId(id);

export const peopleOf = (
  members: readonly OrganizationMember[],
  accounts: readonly Account[] = [],
): Person[] => {
  const known = new Map(accounts.map((account) => [account.id, account]));
  return members.map(({ member_id: id, role }) => ({
    ...known.get(id),
    id,
    role,
  }));
};
