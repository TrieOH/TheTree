import {
  setAnalyticsOptOut as savePreference,
  analyticsPrivacy,
  restoreAnalyticsConsent,
  isAnalyticsOptedOut,
  sanitizeAnalyticsEvent,
  subscribePreference,
} from "@trieoh/front-core/analytics"
export {
  ANALYTICS_OPT_OUT_KEY,
  isAnalyticsOptedOut,
} from "@trieoh/front-core/analytics"
import { useAuth } from "@trieoh/identityx-sdk-ts-react"
import posthog from "posthog-js"
import { PostHogProvider as BasePostHogProvider } from "posthog-js/react"
import { useEffect, useSyncExternalStore, type ReactNode } from "react"

export function setAnalyticsOptOut(optedOut: boolean) {
  savePreference(optedOut)
  if (!posthog.__loaded) return
  if (optedOut) posthog.opt_out_capturing()
  else posthog.opt_in_capturing()
}

export interface PostHogConfig {
  key: string
  host?: string
  /**
   * Pageview capture. Defaults to `"history_change"` - the SDK's own default
   */
  capturePageview?: boolean | "history_change"
  personProfiles?: "identified_only" | "always" | "never"
}

let signedIn = false
function initReactPostHog(config: PostHogConfig, authenticatedOnly = false) {
  if (
    typeof window === "undefined" ||
    !config.key ||
    config.key === "phc_xxx" ||
    isAnalyticsOptedOut() ||
    posthog.__loaded
  )
    return

  posthog.init(config.key, {
    api_host: config.host || "https://us.i.posthog.com",
    person_profiles: config.personProfiles ?? "identified_only",
    capture_pageview: config.capturePageview ?? "history_change",
    defaults: "2026-05-30",
    ...analyticsPrivacy,
    before_send: (event) =>
      authenticatedOnly && !signedIn
        ? null
        : sanitizeAnalyticsEvent(event, config.key),
  })
}

export function PostHogProvider({
  config,
  children,
}: {
  config: PostHogConfig
  children: ReactNode
}) {
  useEffect(() => {
    initReactPostHog(config)
  }, [config.capturePageview, config.host, config.key, config.personProfiles])

  return <BasePostHogProvider client={posthog}>{children}</BasePostHogProvider>
}

export function AuthenticatedPostHogProvider({
  config,
  children,
}: {
  config: PostHogConfig
  children: ReactNode
}) {
  const { auth, isAuthenticated } = useAuth()
  const optedOut = useSyncExternalStore(
    subscribePreference,
    isAnalyticsOptedOut,
    () => true,
  )
  const subject = isAuthenticated && !optedOut ? auth.profile() : null

  useEffect(() => {
    signedIn = !!subject?.id
    if (subject?.id && !isAnalyticsOptedOut()) {
      initReactPostHog(config, true)
      if (posthog.__loaded) {
        restoreAnalyticsConsent(posthog)
        posthog.identify(subject.id)
      }
    } else if (posthog.__loaded && posthog.get_property("$user_id")) {
      posthog.reset()
    }
    return () => {
      signedIn = false
    }
  }, [
    config.capturePageview,
    config.host,
    config.key,
    config.personProfiles,
    subject?.id,
  ])

  return <BasePostHogProvider client={posthog}>{children}</BasePostHogProvider>
}
