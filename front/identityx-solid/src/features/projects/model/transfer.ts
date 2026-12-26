import type {
  MyOrganization,
  ProjectMember,
} from "@trieoh/identityx-api/schemas";
import type { Person } from "@/features/profiles/ui/PersonSelect";
import { shortId } from "./actor";

export function transferCandidates(
  members: readonly ProjectMember[],
  selected: Person | undefined,
  lookup: Person | null | undefined,
  currentId?: string,
  ownerId?: string | null,
) {
  const people = new Map<string, Person>();
  for (const member of members) {
    people.set(member.actor_id, {
      id: member.actor_id,
      name: member.handle || member.email || shortId(member.actor_id),
      email: member.email,
    });
  }
  for (const extra of [selected, lookup]) {
    if (extra && !people.has(extra.id)) people.set(extra.id, extra);
  }
  if (currentId) people.delete(currentId);
  if (ownerId) people.delete(ownerId);
  return [...people.values()];
}

type Organization = Pick<MyOrganization, "id" | "name" | "slug" | "role">;

export function transferDestinations(
  currentOrg: string | null | undefined,
  organizations: readonly Organization[],
) {
  const options = [];
  if (currentOrg) options.push({ value: "personal", label: "My personal account" });
  options.push({ value: "other", label: "Another personal account" });
  for (const org of organizations) {
    if (org.role === "member" || org.id === currentOrg) continue;
    options.push({ value: org.id, label: `${org.name} (@${org.slug})`, name: org.name });
  }
  return options;
}

/** Use the same validated destination for the dialog and the request. */
export function planTransfer(
  target: string,
  options: ReturnType<typeof transferDestinations>,
  currentId?: string,
  person?: Person,
) {
  const destination = options.find((item) => item.value === target);
  if (!destination) return;
  if (target === "personal") {
    if (!currentId) return;
    return {
      input: { target_actor_id: currentId },
      description: "Transfer this project to your personal account? You will own it directly. Organization membership will no longer grant access.",
    };
  }
  if (target === "other") {
    if (!person?.id || person.id === currentId) return;
    return {
      input: { target_actor_id: person.id },
      description: `Transfer this project to ${person.name}? Once the transfer is complete, you will no longer be a project member and will lose access.`,
    };
  }
  return {
    input: { target_organization_id: target },
    description: `Transfer this project to ${destination.name}? Once the transfer is complete, your access will depend on your role in that organization.`,
  };
}
