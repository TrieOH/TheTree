import {
  getBadgeTemplateQuery,
  getEditionBadgesPrintQuery,
  listBadgeTemplatesQuery,
  listEditionBadgeEmissionsQuery,
  listUserBadgesQuery,
} from "@gen/queries";
import type { BadgeTemplate } from "../model";

export const badgeTemplatesQueryOptions = (editionId: string) => {
  const query = listBadgeTemplatesQuery(editionId);
  return {
    queryKey: query.queryKey,
    queryFn: () => query.queryFn() as unknown as Promise<BadgeTemplate[]>,
  };
};

export const badgeTemplateQueryOptions = (templateId: string) => {
  const query = getBadgeTemplateQuery(templateId);
  return {
    queryKey: query.queryKey,
    queryFn: () => query.queryFn() as unknown as Promise<BadgeTemplate>,
  };
};

export const userBadgesQueryOptions = (actorId: string) =>
  listUserBadgesQuery(actorId);

export const badgeEmissionsQueryOptions = (editionId: string) =>
  listEditionBadgeEmissionsQuery(editionId);

export const badgePrintQueryOptions = (
  editionId: string,
  emissionIds?: string[],
) => getEditionBadgesPrintQuery(editionId, { emission_ids: emissionIds });

export * from "./query-keys";
