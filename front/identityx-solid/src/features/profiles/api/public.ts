import { assertDataResponse } from "@/shared/lib/api-response";
import {
  getProfileByHandle,
  listPublicOrgProjects,
} from "@trieoh/identityx-api";
import { appQueryClient } from "@/shared/lib/query-client";
import { profileKeys } from "./query-keys";
import {
  organizationProjectsQueryOptions,
  organizationsQueryOptions,
} from "@/features/organizations/api";
import { projectsQueryOptions } from "@/features/projects/api";
import { profileFields } from "./fields";
import { handlePattern } from "./handle";
const networks: Record<string, string> = {
  github: "github.com/",
  x: "x.com/",
  instagram: "instagram.com/",
  linkedin: "linkedin.com/in/",
  youtube: "youtube.com/@",
};

function networkPrefix(network: string, organization: boolean) {
  const company = organization && network === "linkedin";
  return company ? "linkedin.com/company/" : networks[network];
}

function url(value: string, network?: string, organization = false) {
  if (!value.trim()) return;
  const raw = value.trim();
  try {
    const handle = network && /^[\w@.-]+$/.test(raw);
    const prefix = handle ? networkPrefix(network, organization) : "";
    const link = new URL(
      /^https?:\/\//i.test(raw)
        ? raw
        : "https://" + prefix + raw.replace(/^@/, ""),
    );
    if (link.hostname.includes(".") && !link.username && !link.password)
      return link.href;
  } catch {
    return;
  }
}

export function publicProfileQuery(handle: string, organization: boolean) {
  return {
    queryKey: profileKeys.publicProfile(organization, handle),
    queryFn: async ({ signal }: { signal: AbortSignal }) => {
      if (!handlePattern.test(handle)) return null;
      const result = await getProfileByHandle(
        handle,
        { organization },
        { signal },
      );
      if (
        result.status !== 200 ||
        result.data.visibility !== "public" ||
        result.data.kind !== (organization ? "organization" : "actor")
      )
        return null;
      const fields = profileFields(result.data.profile);
      const links = Object.entries(fields.socials).flatMap(([network, raw]) => {
        if (!Object.hasOwn(networks, network)) return [];
        const href = url(raw, network, organization);
        return href ? [{ network, href }] : [];
      });
      const website = url(fields.website);
      return {
        name: result.data.name || fields.name || handle,
        description: fields.description,
        location: fields.location,
        contact_email: fields.contact_email,
        website: website
          ? { href: website, host: new URL(website).hostname }
          : undefined,
        links,
        pfp_url: result.data.pfp_url,
      };
    },
  };
}

export function publicProjectsQuery(handle: string, organization: boolean) {
  return {
    queryKey: profileKeys.publicProjects(handle),
    enabled: organization && handlePattern.test(handle),
    queryFn: async ({ signal }: { signal: AbortSignal }) => {
      const result = await listPublicOrgProjects(handle, { signal });
      assertDataResponse(result);
      return result.data.items;
    },
  };
}

/** Ids of every project the signed-in viewer can open: personal and joined ones, plus all projects of their organizations. */
export function accessibleProjectsQuery() {
  return {
    queryKey: profileKeys.accessibleProjectIds(),
    queryFn: async ({ signal }: { signal: AbortSignal }) => {
      const orgs = await appQueryClient.query(organizationsQueryOptions());
      const lists = await Promise.all([
        appQueryClient.query(projectsQueryOptions()),
        ...orgs.map((org) =>
          appQueryClient.query(organizationProjectsQueryOptions(org.id)),
        ),
      ]);
      void signal;
      return new Set(lists.flat().map((project) => project.id));
    },
  };
}
