import * as Predicate from "effect/Predicate";

const sensitive =
  /^(?:token|code|state|access_token|refresh_token|data_access_token|id_token|email)$/i;

// Auth callbacks can carry credentials in either the query string or fragment.
export function cleanAnalyticsUrl(raw: unknown) {
  if (typeof raw !== "string" || !/[?#]/.test(raw)) return raw;
  try {
    const url = new URL(raw, "https://placeholder.local");
    let changed = false;
    for (const key of [...url.searchParams.keys()]) {
      if (
        sensitive.test(key) ||
        /^(?:redirect|redirect_uri|returnto|return_to|next|continue)$/i.test(
          key,
        )
      ) {
        url.searchParams.delete(key);
        changed = true;
      }
    }
    if (
      /[#?&](?:token|code|state|access_token|refresh_token|data_access_token|id_token|email)=/i.test(
        url.hash,
      )
    ) {
      url.hash = "";
      changed = true;
    }
    if (!changed) return raw;
    return /^https?:/i.test(raw)
      ? url.toString()
      : url.pathname + url.search + url.hash;
  } catch {
    return "";
  }
}

export const analyticsPrivacy = {
  autocapture: false,
  save_referrer: false,
  get_current_url: (url: string) => url.split(/[?#]/, 1)[0],
  mask_personal_data_properties: true,
  disable_surveys: true,
  disable_product_tours: true,
  disable_conversations: true,
  advanced_disable_feature_flags: true,
  disable_session_recording: true,
  save_campaign_params: false,
  capture_exceptions: false,
  capture_dead_clicks: false,
  rageclick: false,
} as const;

export const ANALYTICS_OPT_OUT_KEY = "trieoh:analytics:opt-out";
let fallbackPreference = false;

export function isAnalyticsOptedOut() {
  if (typeof window === "undefined") return false;
  try {
    return (
      fallbackPreference ||
      window.localStorage.getItem(ANALYTICS_OPT_OUT_KEY) === "1"
    );
  } catch {
    return fallbackPreference;
  }
}

export function setAnalyticsOptOut(optedOut: boolean) {
  if (typeof window === "undefined") return;
  fallbackPreference = optedOut;
  try {
    if (optedOut) window.localStorage.setItem(ANALYTICS_OPT_OUT_KEY, "1");
    else window.localStorage.setItem(ANALYTICS_OPT_OUT_KEY, "0");
    fallbackPreference = false;
  } catch {
    // Even if storage is unavailable, keep the decision for this page.
  }
  window.dispatchEvent(new Event("trieoh:analytics"));
}

// The SDK stores its own opt-out across reloads, even while initialization is deferred.
export function restoreAnalyticsConsent(client: {
  has_opted_out_capturing(): boolean;
  opt_in_capturing(): void;
}) {
  if (!client.has_opted_out_capturing?.() || isAnalyticsOptedOut()) return;
  let explicit = false;
  try {
    explicit = window.localStorage.getItem(ANALYTICS_OPT_OUT_KEY) === "0";
  } catch {
    return;
  }
  if (explicit) client.opt_in_capturing();
}

export function subscribePreference(update: () => void) {
  const storage = (e: StorageEvent) => {
    if (e.key === ANALYTICS_OPT_OUT_KEY || e.key === null) update();
  };
  window.addEventListener("trieoh:analytics", update);
  window.addEventListener("storage", storage);
  return () => {
    window.removeEventListener("trieoh:analytics", update);
    window.removeEventListener("storage", storage);
  };
}

// Keep PostHog's project token and distinct_id. Only scrub event properties.
function scrub(value: unknown, key: string, depth = 0): unknown {
  if (depth > 12) return null;
  if (typeof value === "string") {
    if (
      /url|referrer|href|pathname|redirect|return_to|^path$/i.test(key) ||
      /^(?:https?:\/\/|\/)/i.test(value)
    ) {
      value = value.split(/[?#]/, 1)[0];
    }
    if (
      typeof value === "string" &&
      /@|%40|(?:token|code|state|email)(?:=|%3d)/i.test(value)
    )
      return null;
    return value;
  }
  if (!Predicate.isObjectOrArray(value)) return value;
  if (Array.isArray(value)) return value.map((v) => scrub(v, key, depth + 1));
  return Object.fromEntries(
    Object.entries(value)
      .filter(
        ([field]) =>
          !sensitive.test(field.replace(/^\$/, "")) &&
          !/email|password|authorization|(?:access|refresh|id)Token/i.test(
            field,
          ),
      )
      .map(([field, item]) => [field, scrub(item, field, depth + 1)]),
  );
}

export function sanitizeAnalyticsEvent<T extends object>(
  event: T | null,
  projectKey: string,
): T | null {
  if (!event || isAnalyticsOptedOut()) return null;
  const clean = { ...event } as Record<string, unknown>;
  for (const key of ["properties", "$set", "$set_once"]) {
    if (clean[key]) clean[key] = scrub(clean[key], key);
  }
  if (Predicate.isObjectOrArray(clean.properties)) {
    clean.properties = { ...clean.properties, token: projectKey };
  }
  return clean as T;
}
