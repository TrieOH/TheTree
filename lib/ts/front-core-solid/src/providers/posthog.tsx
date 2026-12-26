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
import { useAuth } from "@trieoh/identityx-sdk-ts-solid"
import type {
  CaptureResult,
  PostHog,
  PostHogConfig as SDKConfig,
} from "posthog-js"
import {
  createEffect,
  createSignal,
  onCleanup,
  onSettled,
  type ParentProps,
} from "solid-js"

export function setAnalyticsOptOut(optedOut: boolean) {
  savePreference(optedOut)
  if (!client?.__loaded) return
  if (optedOut) client.opt_out_capturing()
  else client.opt_in_capturing()
}

export function useAnalyticsOptOut() {
  const [optedOut, setOptedOut] = createSignal(isAnalyticsOptedOut())
  if (typeof window !== "undefined") {
    onCleanup(subscribePreference(() => setOptedOut(isAnalyticsOptedOut())))
  }
  return optedOut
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
    | "autocapture"
    | "before_send"
    | "disable_session_recording"
    | "save_campaign_params"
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
  const optedOut = useAnalyticsOptOut()
  onCleanup(() => identify(undefined))

  createEffect(
    () => {
      if (isInitializing()) return undefined
      const subject = isAuthenticated() && !optedOut() ? auth.profile() : null
      return subject?.id ?? null
    },
    (id) => {
      if (id === undefined) return
      if (id && !isAnalyticsOptedOut()) {
        initPostHog(props.config, true)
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

  if (id) {
    restoreAnalyticsConsent(client)
    client.identify(id)
  } else if (client.get_property("$user_id")) client.reset()
}

function whenIdle(task: () => void) {
  if (typeof requestIdleCallback === "function") {
    requestIdleCallback(task, { timeout: 4000 })
  } else {
    setTimeout(task, 1)
  }
}

function initPostHog(config: PostHogConfig, authenticatedOnly = false) {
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
    void import("posthog-js")
      .then(({ default: posthog }) => {
        if (isAnalyticsOptedOut() || (authenticatedOnly && !identity)) return
        if (!posthog.__loaded) {
          const userBeforeSend = config.options?.before_send
          posthog.init(config.key, {
            api_host: config.host || "https://us.i.posthog.com",
            person_profiles: config.personProfiles ?? "identified_only",
            capture_pageview: config.capturePageview ?? "history_change",
            defaults: "2026-05-30",
            ...config.options,
            ...analyticsPrivacy,
            before_send: (event) => {
              if (authenticatedOnly && !identity) return null
              let current: CaptureResult | null = sanitizeAnalyticsEvent(
                event,
                config.key,
              )
              for (const hook of Array.isArray(userBeforeSend)
                ? userBeforeSend
                : userBeforeSend
                  ? [userBeforeSend]
                  : []) {
                if (!current) return null
                current = sanitizeAnalyticsEvent(hook(current), config.key)
              }
              return current
            },
          })
        }
        client = posthog
        if (isAnalyticsOptedOut()) {
          posthog.opt_out_capturing()
        } else if (identity) {
          identify(identity)
        }
      })
      .finally(() => {
        booting = false
      })
  })
}
