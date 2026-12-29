export { AuthContextUpdater } from "./providers/auth-context"
export {
  AuthenticatedPostHogProvider,
  isAnalyticsOptedOut,
  useAnalyticsOptOut,
  PostHogProvider,
  setAnalyticsOptOut,
} from "./providers/posthog"
export type { PostHogConfig } from "./providers/posthog"
export {
  TanStackQueryProvider,
  QueryClient,
  createQueryClient,
  QueryError,
  queryError,
  useQueryClient,
  useMutation,
  useQuery,
  usePagedQuery,
} from "./providers/tanstack-query"
export type { Page, PagedQuery, QueryClientConfig } from "./providers/tanstack-query"
export type { RouterSession } from "./providers/auth-context"
export {
  Schema,
  createSchema,
  getFieldErrors,
  minLength,
  maxLength,
  pattern,
  uuid,
  min,
  max,
  positive,
  nonNegative,
  refine,
} from "./lib/effect-schema"
export type {
  CheckOptions,
  Infer,
  StandardCompatibleSchema,
  StandardSchemaProperties,
  ValidationFailure,
  ValidationResult,
  ValidationSuccess,
  Writable,
} from "./lib/effect-schema"
export { AccountGate } from "./account/account-gate"
export {
  fetchLegalDocument,
  legalText,
  useSignUpDocuments,
} from "./lib/legal-documents"
export type { LegalUrls } from "./lib/legal-documents"

export { AccountActions } from "./account/account-actions"
export { LegalDocumentState, LegalPage } from "./account/legal-page"
