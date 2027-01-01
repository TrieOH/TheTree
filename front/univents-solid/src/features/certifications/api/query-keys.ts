import {
  getCertificationQuery,
  getCertificationTemplateQuery,
  listCertificationEmissionErrorsQuery,
  listCertificationTemplateLinksQuery,
  listCertificationTemplatesQuery,
  listEditionCertificationsQuery,
  listMyCertificationsQuery,
  verifyCertificationQuery,
} from "@gen/queries";

export const certificationKeys = {
  all: ["univents", "certifications"] as const,

  templates: () => listCertificationTemplatesQuery.queryKey,
  templateLists: () => listCertificationTemplatesQuery.queryKey,
  templatesByEdition: (editionId: string) =>
    listCertificationTemplatesQuery(editionId).queryKey,
  templateById: (templateId: string) =>
    getCertificationTemplateQuery(templateId).queryKey,
  templateLinks: (templateId: string) =>
    listCertificationTemplateLinksQuery(templateId).queryKey,
  allEditionProgramLinks: () =>
    ["univents", "certifications", "edition-program-links"] as const,
  editionProgramLinks: (editionId: string, templateIdsKey?: string) =>
    [
      ...certificationKeys.allEditionProgramLinks(),
      editionId,
      ...(templateIdsKey ? [templateIdsKey] : []),
    ] as const,

  issued: () => listEditionCertificationsQuery.queryKey,
  issuedById: (certificationId: string) =>
    getCertificationQuery(certificationId).queryKey,
  issuedByUser: (actorId?: string) =>
    ["univents", "certifications", "issued", "user", actorId ?? "mine"] as const,
  issuedByEdition: (editionId: string) =>
    listEditionCertificationsQuery(editionId).queryKey,
  emissionErrorsByEdition: (editionId: string) =>
    listCertificationEmissionErrorsQuery(editionId).queryKey,

  verification: (hash: string) => verifyCertificationQuery(hash).queryKey,

  mine: () => listMyCertificationsQuery().queryKey,
};
