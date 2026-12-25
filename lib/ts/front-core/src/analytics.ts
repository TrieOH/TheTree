const sensitive =
  /^(?:token|code|state|access_token|refresh_token|data_access_token|id_token|email)$/i;

// Auth callbacks can carry credentials in either the query string or fragment.
export function cleanAnalyticsUrl(raw: unknown) {
  if (typeof raw !== "string" || !/[?#]/.test(raw)) return raw;
  try {
    const url = new URL(raw, "https://placeholder.local");
    let changed = false;
    for (const key of [...url.searchParams.keys()]) {
      if (sensitive.test(key)) {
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
