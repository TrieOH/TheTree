import {
  getCertificationTemplateQuery,
  listCertificationEmissionErrorsQuery,
  listCertificationTemplateLinksQuery,
  listCertificationTemplatesQuery,
  listEditionCertificationsQuery,
  listMyCertificationsQuery,
  verifyCertificationQuery,
} from "@gen/queries";
import type { QueryClient } from "@trieoh/front-core-solid";
import { Effect } from "effect";
import type {
  CertificationTemplateI,
  CertificationTemplateProgramI,
  VerifyCertificationResponseI,
} from "../model";
import { certificationKeys } from "./query-keys";

export const myCertificationsQueryOptions = () => listMyCertificationsQuery();

export const allCertificationTemplatesQueryOptions = (editionId: string) => {
  const query = listCertificationTemplatesQuery(editionId);
  return {
    queryKey: query.queryKey,
    queryFn: () => query.queryFn() as unknown as Promise<CertificationTemplateI[]>,
  };
};

export const certificationTemplateQueryOptions = (templateId: string) => {
  const query = getCertificationTemplateQuery(templateId);
  return {
    queryKey: query.queryKey,
    queryFn: () => query.queryFn() as unknown as Promise<CertificationTemplateI>,
  };
};

export const certificationsByEditionQueryOptions = (editionId: string) =>
  listEditionCertificationsQuery(editionId);

export const emissionErrorsByEditionQueryOptions = (editionId: string) =>
  listCertificationEmissionErrorsQuery(editionId);

export const certificationTemplateLinksQueryOptions = (templateId: string) =>
  listCertificationTemplateLinksQuery(templateId);

export const fetchEditionProgramTemplateLinksEffect = (
  templates: CertificationTemplateI[],
  queryClient?: QueryClient,
) =>
  Effect.gen(function* () {
    if (templates.length === 0) return new Map<string, string>();

    const results = yield* Effect.forEach(
      templates,
      (template) =>
        Effect.tryPromise({
          try: () => {
            if (queryClient) {
              return queryClient.query(
                certificationTemplateLinksQueryOptions(template.id),
              );
            }
            return listCertificationTemplateLinksQuery(template.id).queryFn();
          },
          catch: () => [] as CertificationTemplateProgramI[],
        }).pipe(
          Effect.map((links) => ({
            templateId: template.id,
            links: links ?? [],
          })),
        ),
      { concurrency: "unbounded" },
    );

    const map = new Map<string, string>();
    for (const { templateId, links } of results) {
      for (const link of links) {
        map.set(link.program_id, templateId);
      }
    }
    return map;
  });

export const editionProgramTemplateLinksQueryOptions = (
  editionId: string,
  templates: CertificationTemplateI[],
  queryClient?: QueryClient,
) => {
  const templateIdsKey = templates
    .map((t) => t.id)
    .sort()
    .join(",");

  return {
    queryKey: certificationKeys.editionProgramLinks(editionId, templateIdsKey),
    queryFn: () =>
      Effect.runPromise(
        fetchEditionProgramTemplateLinksEffect(templates, queryClient),
      ),
    enabled: Boolean(editionId && templates.length > 0),
  };
};

export const certificationVerificationQueryOptions = (hash: string) => {
  const query = verifyCertificationQuery(hash);
  return {
    queryKey: query.queryKey,
    queryFn: () => query.queryFn() as Promise<VerifyCertificationResponseI>,
  };
};

export * from "./query-keys";
