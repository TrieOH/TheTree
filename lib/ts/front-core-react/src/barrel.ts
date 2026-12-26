// Providers
export {
  isAnalyticsOptedOut, setAnalyticsOptOut,
  AuthenticatedPostHogProvider,
  PostHogProvider,
} from "./providers/posthog"
export type { PostHogConfig } from "./providers/posthog"
export {
  TanStackQueryProvider,
  createQueryClient,
  QueryError,
  queryError,
} from "./providers/tanstack-query"
export type { QueryClientConfig } from "./providers/tanstack-query"
export { AuthContextUpdater } from "./providers/auth-context"

// Route guards
export { requireAuth, requireGuest, requireSetup, requireSetupNotDone } from "./guards/route-guards"

// Hooks
export { useAuthActions } from "./hooks/use-auth-actions"

// Account and legal documents
export {
  legalLabel,
  legalUrl,
  useLegalDocument,
  useSignUpDocuments,
} from "./account/legal-documents"
export type { LegalKind, LegalStatus } from "./account/legal-documents"
export { useAccountActions, useUsageAnalytics } from "./account/use-account-actions"
export { useAccountGate } from "./account/use-account-gate"
export type { AccountGateState } from "./account/use-account-gate"
