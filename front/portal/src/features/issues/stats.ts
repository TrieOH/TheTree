import { SERVICES, SHARED_COLOR } from "@/features/catalog/services";
import type { Issue, Priority } from "./model";

/** Most urgent first; issues without a priority go last. */
export const PRIORITIES: readonly Priority[] = [1, 2, 3, 4, 0];

export interface Owner {
  /** The service's id, or the Linear project's name. */
  id: string;
  name: string;
  color: string;
}

/** What an issue is about: a product, or a Linear project of its own like Infra. */
export function ownerOf(issue: Pick<Issue, "service" | "project">): Owner {
  const service = SERVICES.find((s) => s.id === issue.service);
  if (service) return { id: service.id, name: service.name, color: service.color };
  const name = issue.project ?? "No project";
  return { id: name, name, color: SHARED_COLOR };
}

/** Everything these issues are about: products in their usual order, then the rest by name. */
export function ownersIn(issues: readonly Issue[]): Owner[] {
  const found = new Map(issues.map((issue) => [ownerOf(issue).id, ownerOf(issue)]));
  const rank = (id: string) => {
    const at = SERVICES.findIndex((s) => s.id === id);
    return at < 0 ? SERVICES.length : at;
  };
  return [...found.values()].sort((a, b) => rank(a.id) - rank(b.id) || a.name.localeCompare(b.name));
}

/** How long an issue was open, or null while it still is. */
export const openFor = (issue: Pick<Issue, "createdAt" | "completedAt">): number | null =>
  issue.completedAt ? Date.parse(issue.completedAt) - Date.parse(issue.createdAt) : null;

/** What the end of an issue's line says: `IdentityX, bug, in progress, Sophia`. */
export function issueNotes(issue: Issue): string {
  return [
    ownerOf(issue).name,
    issue.labels.some((label) => label.toLowerCase() === "bug") && "bug",
    issue.stateType === "started" && issue.state.toLowerCase(),
    issue.assignee?.split(" ")[0],
  ]
    .filter(Boolean)
    .join(", ");
}
