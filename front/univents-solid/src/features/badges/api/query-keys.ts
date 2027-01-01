import {
  getBadgeTemplateQuery,
  getEditionBadgesPrintQuery,
  listBadgeTemplatesQuery,
  listEditionBadgeEmissionsQuery,
  listUserBadgesQuery,
} from "@gen/queries";

export const badgeKeys = {
  all: ["univents", "badges"] as const,
  byEdition: (editionId: string) => listBadgeTemplatesQuery(editionId).queryKey,
  detail: (templateId: string) => getBadgeTemplateQuery(templateId).queryKey,
  users: () => listUserBadgesQuery.queryKey,
  user: (userId: string) => listUserBadgesQuery(userId).queryKey,
  emissions: (editionId: string) =>
    listEditionBadgeEmissionsQuery(editionId).queryKey,
  print: (editionId: string, emissionIds?: string[]) =>
    getEditionBadgesPrintQuery(editionId, { emission_ids: emissionIds })
      .queryKey,
  printByEdition: (editionId: string) =>
    [...getEditionBadgesPrintQuery.queryKey, editionId] as const,
};
