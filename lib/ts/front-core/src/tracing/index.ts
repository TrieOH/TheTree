export * from "./spans"

/** Load instrumentation in the background. Its failure must not block the app. */
export async function startBrowserTracing(service: string, apiURL?: string) {
  if (typeof window === "undefined") return

  try {
    const { initBrowserTracing } = await import("./browser")
    initBrowserTracing(service, true, apiURL ? [apiURL] : [])
  } catch (error) {
    console.warn("Browser tracing could not start.", error)
  }
}
