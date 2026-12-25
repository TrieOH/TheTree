import { cleanAnalyticsUrl } from "@trieoh/front-core/analytics"
import { useAuth } from "@trieoh/identityx-sdk-ts-react"
import posthog, { type CaptureResult } from "posthog-js"
import { PostHogProvider as BasePostHogProvider } from "posthog-js/react"
import { useEffect, useSyncExternalStore, type ReactNode } from "react"

export const ANALYTICS_OPT_OUT_KEY = "trieoh:analytics:opt-out"

function sanitizeEvent(event: CaptureResult | null): CaptureResult | null {
  if (!event) return null
  if (isAnalyticsOptedOut()) return null
  if (event.properties) {
    for (const key of ["$current_url", "$referrer", "$pathname", "$initial_current_url", "$initial_referrer", "$entry_current_url", "$entry_referrer", "$href"]) {
      if (key in event.properties) {
        event.properties[key] = cleanAnalyticsUrl(event.properties[key])
      }
    }
  }
  return event
}

export function isAnalyticsOptedOut(): boolean {
  if (typeof window === "undefined") return false
  try {
    return window.localStorage.getItem(ANALYTICS_OPT_OUT_KEY) === "1"
  } catch {
    return false
  }
}

export function setAnalyticsOptOut(optedOut: boolean): void {
  if (typeof window !== "undefined") {
    try {
      if (optedOut) window.localStorage.setItem(ANALYTICS_OPT_OUT_KEY, "1")
      else window.localStorage.removeItem(ANALYTICS_OPT_OUT_KEY)
    } catch {
      // Ignore storage failures in restricted contexts.
    }
  }
  if (typeof window !== "undefined") window.dispatchEvent(new Event("trieoh:analytics"))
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

function subscribePreference(update: () => void) {
  window.addEventListener("trieoh:analytics", update)
  return () => window.removeEventListener("trieoh:analytics", update)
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
    before_send: event => authenticatedOnly && !signedIn ? null : sanitizeEvent(event),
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
  const optedOut = useSyncExternalStore(subscribePreference, isAnalyticsOptedOut, () => true)
  const subject = isAuthenticated && !optedOut ? auth.profile() : null

  useEffect(() => {
    signedIn = !!subject?.id
    if (subject?.id && !isAnalyticsOptedOut()) {
      initReactPostHog(config, true)
      if (posthog.__loaded) {
        posthog.identify(subject.id)
      }
    } else if (posthog.__loaded && posthog.get_property("$user_id")) {
      posthog.reset()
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
