export type ProjectLegalKind = "terms" | "privacy_policy";
export type PlatformLegalKind = "terms" | "privacy_policy" | "project_agreement";

export const legalKeys = {
  all: ["legal"] as const,
  platform: (kind: PlatformLegalKind) =>
    [...legalKeys.all, "platform", kind] as const,
  platformVersions: (kind: PlatformLegalKind) =>
    [...legalKeys.platform(kind), "versions"] as const,
  project: (projectId: string) => [...legalKeys.all, "project", projectId] as const,
  document: (projectId: string, kind: ProjectLegalKind) =>
    [...legalKeys.project(projectId), kind, "document"] as const,
  versions: (projectId: string, kind: ProjectLegalKind) =>
    [...legalKeys.project(projectId), kind, "versions"] as const,
  draft: (projectId: string, kind: ProjectLegalKind) =>
    [...legalKeys.project(projectId), kind, "draft"] as const,
  stats: (projectId: string, kind: ProjectLegalKind) =>
    [...legalKeys.project(projectId), kind, "stats"] as const,
  acceptances: (projectId: string, kind: ProjectLegalKind) =>
    [...legalKeys.project(projectId), kind, "acceptances"] as const,
};

export const tosKeys = legalKeys;
