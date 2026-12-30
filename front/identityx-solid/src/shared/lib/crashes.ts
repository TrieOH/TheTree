import * as Predicate from "effect/Predicate";
import type { CaptureResult, PostHog } from "posthog-js";
import { isAnalyticsOptedOut } from "@trieoh/front-core/analytics";

// Crash reports for every visitor, logged in or not, so they never say who it
// was: a client of their own, kept in memory, apart from the usage analytics
// that start after login. PostHog is only downloaded once something crashes.

export interface CrashConfig {
  /** Which site it is. All of ours share one PostHog project. */
  app: string;
  /** The release, e.g. `v0.20.0`. */
  version?: string;
  key?: string;
  host?: string;
}

/** A page that crashes in a loop must not send thousands of reports. */
const MAX_REPORTS = 10;

let config: CrashConfig | undefined;
let client: Promise<PostHog> | undefined;
let sent = 0;
let seen = new WeakSet<object>();
let messages = new Set<string>();

/** Everything a report may contain. Whatever else PostHog adds is dropped. */
const ALLOWED = new Set([
  "token",
  "distinct_id",
  "app",
  "version",
  "$exception_list",
  "$exception_level",
  "$exception_handled",
  "$process_person_profile",
  "$host",
  "$pathname",
  "$browser",
  "$browser_version",
  "$os",
  "$os_version",
  "$device_type",
  "$lib",
  "$lib_version",
  "$insert_id",
  "$time",
]);

const EMAIL = /[^\s@"'<>(),;:]+(?:@|%40)[\w-]+(?:\.[\w-]+)+/gi;
const CREDENTIAL =
  /((?:token|code|state|secret|password|email)(?:=|%3d))[^\s&"'<>]+/gi;
const BEARER = /\b(?:bearer\s+\S+|eyJ[\w-]+\.[\w-]+\.[\w-]*)/gi;
/** CPF, CNPJ, phone and card numbers, with or without punctuation. */
const LONG_NUMBER = /\b\d(?:[ ./-]?\d){9,}\b/g;
const UUID = /[0-9a-f]{8}-(?:[0-9a-f]{4}-){3}[0-9a-f]{12}/gi;

/** An error's text without what could tell who the visitor is. */
export function cleanCrashText(text: string): string {
  return text
    .replace(UUID, "{id}")
    .replace(BEARER, "{token}")
    .replace(CREDENTIAL, "$1{hidden}")
    .replace(EMAIL, "{email}")
    .replace(LONG_NUMBER, "{number}");
}

/** The page, without IDs and without the name in a profile's address. */
export function cleanCrashPath(path: string): string {
  return cleanCrashText(path.split(/[?#]/, 1)[0]).replace(
    /^(\/(?:profile|org|user|u)\/)(?!edit(?:\/|$))[^/]+/,
    "$1{name}",
  );
}

function cleanException(item: unknown): unknown {
  if (!Predicate.isObject(item)) return item;
  const clean: Record<string, unknown> = { ...item };
  if (typeof clean.value === "string") clean.value = cleanCrashText(clean.value);
  return clean;
}

export function cleanCrashEvent(
  event: CaptureResult | null,
): CaptureResult | null {
  if (!event || event.event !== "$exception") return null;
  const properties = Object.fromEntries(
    Object.entries(event.properties).filter(([key]) => ALLOWED.has(key)),
  );
  if (Array.isArray(properties.$exception_list)) {
    properties.$exception_list = properties.$exception_list.map(cleanException);
  }
  if (typeof properties.$pathname === "string") {
    properties.$pathname = cleanCrashPath(properties.$pathname);
  }
  const { $set: _set, $set_once: _setOnce, ...rest } = event;
  return { ...rest, properties };
}

const text = (error: unknown) =>
  error instanceof Error ? `${error.name}: ${error.message}` : String(error);

/**
 * Not a crash of ours: a request the API or the network refused (the APIs count
 * and alert on those), one the page itself cancelled, or a script from another
 * site, whose errors the browser hides.
 */
export function isExpected(error: unknown): boolean {
  if (error === null || error === undefined) return true;
  if (Predicate.hasProperty(error, "envelope")) return true;
  const message = text(error);
  if (/dynamically imported module|importing a module script/i.test(message)) {
    return false;
  }
  return /AbortError|ResizeObserver loop|^(?:Error: )?Script error\.?$|failed to fetch|networkerror|network request failed|load failed/i.test(
    message,
  );
}

function load(current: CrashConfig): Promise<PostHog> {
  client ??= import("posthog-js").then(({ default: posthog }) =>
    posthog.init(
      current.key ?? "",
      {
        api_host: current.host || "https://us.i.posthog.com",
        defaults: "2026-05-30",
        persistence: "memory",
        person_profiles: "never",
        autocapture: false,
        capture_pageview: false,
        capture_pageleave: false,
        capture_performance: false,
        capture_dead_clicks: false,
        capture_exceptions: false,
        rageclick: false,
        disable_session_recording: true,
        disable_surveys: true,
        disable_product_tours: true,
        disable_conversations: true,
        disable_external_dependency_loading: true,
        advanced_disable_flags: true,
        save_referrer: false,
        save_campaign_params: false,
        before_send: cleanCrashEvent,
      },
      "crashes",
    ),
  );
  return client;
}

/** Reports a crash the page caught itself, like an error screen does. */
export function reportCrash(error: unknown, handled = true): void {
  const current = config;
  if (!current || sent >= MAX_REPORTS || isAnalyticsOptedOut()) return;
  if (isExpected(error)) return;

  // An error screen and the browser can both see the same error.
  if (typeof error === "object" && error !== null) {
    if (seen.has(error)) return;
    seen.add(error);
  }
  const message = text(error);
  if (messages.has(message)) return;
  messages.add(message);
  sent += 1;

  load(current)
    .then((posthog) => {
      posthog.captureException(error, {
        app: current.app,
        version: current.version || "unknown",
        $exception_handled: handled,
      });
    })
    .catch((cause: unknown) => {
      // Offline, or blocked by the visitor. Try again on the next crash.
      client = undefined;
      console.warn("[crashes] report not sent", cause);
    });
}

const onError = (event: ErrorEvent) =>
  reportCrash(event.error ?? event.message, false);
const onRejection = (event: PromiseRejectionEvent) =>
  reportCrash(event.reason, false);

/** Starts listening. Without a key, as in local development, it does nothing. */
export function startCrashReports(next: CrashConfig): void {
  const key = next.key?.trim();
  if (typeof window === "undefined" || !key || /^phc_(?:x+)?$/.test(key)) return;
  const first = !config;
  config = { ...next, key };
  if (!first) return;
  window.addEventListener("error", onError);
  window.addEventListener("unhandledrejection", onRejection);
}

/** For tests. */
export function resetCrashReports(): void {
  if (typeof window !== "undefined") {
    window.removeEventListener("error", onError);
    window.removeEventListener("unhandledrejection", onRejection);
  }
  config = undefined;
  client = undefined;
  sent = 0;
  seen = new WeakSet();
  messages = new Set();
}
