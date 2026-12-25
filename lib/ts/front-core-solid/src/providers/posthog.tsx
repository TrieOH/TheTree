import { useAuth } from "@trieoh/identityx-sdk-ts-solid"
import type { CaptureResult, PostHog, PostHogConfig as SDKConfig } from "posthog-js"
import { createEffect, onSettled, type ParentProps } from "solid-js"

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

function sanitizeEvent(
  event: CaptureResult | null,
  userBeforeSend?: SDKConfig["before_send"],
): CaptureResult | null {
  if (!event) return null
  if (event.properties) {
    for (const key of ["$current_url", "$referrer", "$pathname"]) {
      if (key in event.properties) {
        event.properties[key] = stripSensitiveQueryParams(event.properties[key])
      }
    }
  }
  if (typeof userBeforeSend === "function") {
    return userBeforeSend(event)
  }
  if (Array.isArray(userBeforeSend)) {
    let current: CaptureResult | null = event
    for (const fn of userBeforeSend) {
      if (!current) return null
      current = fn(current)
    }
    return current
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
  if (!client?.__loaded) return
  if (optedOut) client.opt_out_capturing()
  else client.opt_in_capturing()
}

export interface PostHogConfig {
  key: string
  host?: string
  /**
   * Pageview capture. Defaults to `"history_change"` - the SDK's own default
   */
  capturePageview?: boolean | "history_change"
  personProfiles?: "identified_only" | "always" | "never"
  options?: Pick<
    Partial<SDKConfig>,
    "autocapture" | "before_send" | "disable_session_recording" | "save_campaign_params"
  >
}

/**
 * Boot PostHog analytics.
 */
export function PostHogProvider(props: ParentProps<{ config: PostHogConfig }>) {
  onSettled(() => {
    if (!isAnalyticsOptedOut()) initPostHog(props.config)
  })

  return props.children
}

/**
 * Starts PostHog only after login, identifies with the user ID only (no email),
 * strips sensitive tokens from URLs, and respects the analytics opt-out toggle.
 */
export function AuthenticatedPostHogProvider(
  props: ParentProps<{ config: PostHogConfig }>,
) {
  const { auth, isAuthenticated, isInitializing } = useAuth()

  createEffect(
    () => {
      if (isInitializing()) return undefined
      const subject = isAuthenticated() ? auth.profile() : null
      return subject?.id ?? null
    },
    (id) => {
      if (id === undefined) return
      if (id && !isAnalyticsOptedOut()) {
        initPostHog(props.config)
      }
      identify(id ?? undefined)
    },
  )

  return props.children
}

// posthog-js is ~74 kB brotli: it is fetched as its own chunk once the browser
// is idle, so analytics never competes with the first render for bandwidth.
let client: PostHog | undefined
let booting = false
let identity: string | undefined

function identify(id: string | undefined) {
  identity = id
  if (!client?.__loaded) return

  if (id) client.identify(id)
  else if (client.get_property("$user_id")) client.reset()
}

function whenIdle(task: () => void) {
  if (typeof requestIdleCallback === "function") {
    requestIdleCallback(task, { timeout: 4000 })
  } else {
    setTimeout(task, 1)
  }
}

function initPostHog(config: PostHogConfig) {
  // SSR renders the provider too, and a placeholder key means "not configured"
  if (
    typeof window === "undefined" ||
    !config.key ||
    config.key === "phc_xxx" ||
    isAnalyticsOptedOut() ||
    booting ||
    client?.__loaded
  ) {
    return
  }
  booting = true

  whenIdle(() => {
    void import("posthog-js").then(({ default: posthog }) => {
      if (!posthog.__loaded) {
        const userBeforeSend = config.options?.before_send
        posthog.init(config.key, {
          api_host: config.host || "https://us.i.posthog.com",
          person_profiles: config.personProfiles ?? "identified_only",
          capture_pageview: config.capturePageview ?? "history_change",
          defaults: "2026-05-30",
          ...config.options,
          before_send: (event) => sanitizeEvent(event, userBeforeSend),
        })
      }
      client = posthog
      if (isAnalyticsOptedOut()) {
        posthog.opt_out_capturing()
      } else if (identity) {
        identify(identity)
      }
    }).finally(() => {
      booting = false
    })
  })
}
