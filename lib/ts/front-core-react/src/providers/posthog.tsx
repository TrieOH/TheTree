import { useAuth } from "@trieoh/identityx-sdk-ts-react"
import posthog, { type CaptureResult } from "posthog-js"
import { PostHogProvider as BasePostHogProvider } from "posthog-js/react"
import { useEffect, type ReactNode } from "react"

export const ANALYTICS_OPT_OUT_KEY = "trieoh:analytics:opt-out"

const SENSITIVE_PARAMS = new Set([
  "token",
  "code",
  "state",
  "access_token",
  "refresh_token",
  "data_access_token",
])

function stripSensitiveQueryParams(rawUrl: unknown): unknown {
  if (typeof rawUrl !== "string" || !rawUrl.includes("?")) return rawUrl
  try {
    const parsed = new URL(rawUrl, "https://placeholder.local")
    let changed = false
    for (const key of [...parsed.searchParams.keys()]) {
      if (SENSITIVE_PARAMS.has(key.toLowerCase())) {
        parsed.searchParams.delete(key)
        changed = true
      }
    }
    if (!changed) return rawUrl
    return rawUrl.startsWith("http")
      ? parsed.toString()
      : `${parsed.pathname}${parsed.search}${parsed.hash}`
  } catch {
    return rawUrl
  }
}

function sanitizeEvent(event: CaptureResult | null): CaptureResult | null {
  if (!event) return null
  if (event.properties) {
    for (const key of ["$current_url", "$referrer", "$pathname"]) {
      if (key in event.properties) {
        event.properties[key] = stripSensitiveQueryParams(event.properties[key])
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

function initReactPostHog(config: PostHogConfig) {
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
    before_send: sanitizeEvent,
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
  const subject = isAuthenticated ? auth.profile() : null

  useEffect(() => {
    if (subject?.id && !isAnalyticsOptedOut()) {
      initReactPostHog(config)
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
