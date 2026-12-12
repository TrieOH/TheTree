export function safeDestination(value: unknown) {
  if (typeof value !== "string" || !value.startsWith("/")) return;
  try {
    const url = new URL(value, "https://identity.invalid");
    if (
      url.origin === "https://identity.invalid" &&
      !url.pathname.startsWith("//") &&
      !/^\/auth(?:\/|$)/i.test(url.pathname)
    )
      return url.pathname + url.search + url.hash;
  } catch {
    return;
  }
}

const key = "identityx.oauth.returnTo";

export function rememberDestination(destination?: string) {
  try {
    if (destination) sessionStorage.setItem(key, destination);
    else sessionStorage.removeItem(key);
  } catch {
    // A blocked storage area should not prevent signing in.
  }
}

export function takeDestination() {
  try {
    const destination = sessionStorage.getItem(key);
    sessionStorage.removeItem(key);
    return safeDestination(destination);
  } catch {
    return undefined;
  }
}
