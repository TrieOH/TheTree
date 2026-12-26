import { context, propagation, ROOT_CONTEXT, trace, type Context, type Span } from "@opentelemetry/api"
import { resourceFromAttributes } from "@opentelemetry/resources"
import { ATTR_SERVICE_NAME } from "@opentelemetry/semantic-conventions"
import { CompositePropagator, W3CBaggagePropagator, W3CTraceContextPropagator } from "@opentelemetry/core"
import {
  BatchSpanProcessor,
  StackContextManager,
  TracerProvider,
  type ReadableSpan,
  type SpanExporter,
  type SpanProcessor,
} from "@opentelemetry/sdk-trace"
import { FetchInstrumentation } from "@opentelemetry/instrumentation-fetch"
import { registerInstrumentations } from "@opentelemetry/instrumentation"
import { JsonTraceSerializer } from "@opentelemetry/otlp-transformer"

import { TRACES_INGEST_PATH } from "./constants"

export * from "./spans"

const tracer = trace.getTracer("trieoh-front")

let provider: TracerProvider | undefined
let pageSpan: Span | undefined
let pagePath: string | undefined
let pageSpanEnded = false

class ComponentSpanProcessor implements SpanProcessor {
  constructor(private readonly delegate: SpanProcessor) { }

  onStart(
    span: Parameters<SpanProcessor["onStart"]>[0],
    parentContext: Context,
  ): void {
    span.setAttribute("component", "web")
    this.delegate.onStart(span, parentContext)
  }

  onEnd(span: Parameters<SpanProcessor["onEnd"]>[0]): void {
    this.delegate.onEnd(span)
  }

  forceFlush(): Promise<void> {
    return this.delegate.forceFlush()
  }

  shutdown(): Promise<void> {
    return this.delegate.shutdown()
  }
}

class KeepaliveSpanExporter implements SpanExporter {
  constructor(private readonly url: string) { }

  export(
    spans: ReadableSpan[],
    resultCallback: Parameters<SpanExporter["export"]>[1],
  ): void {
    let payload: Uint8Array | undefined
    try {
      payload = JsonTraceSerializer.serializeRequest(spans)
    } catch (error) {
      const normalized = error instanceof Error ? error : new Error(String(error))
      console.error("[tracing] failed to serialize spans", normalized)
      resultCallback({ code: 1, error: normalized })
      return
    }

    void fetch(this.url, {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: payload ? new TextDecoder().decode(payload) : undefined,
      keepalive: true,
    })
      .then((response) => {
        if (!response.ok) {
          throw new Error(`Trace ingest failed: ${response.status}`)
        }
        resultCallback({ code: 0 })
      })
      .catch((error: unknown) => {
        console.error("[tracing] failed to export spans", error)
        resultCallback({
          code: 1,
          error: error instanceof Error ? error : new Error(String(error)),
        })
      })
  }

  shutdown(): Promise<void> {
    return Promise.resolve()
  }
}

export function browserTracingResource(serviceName: string) {
  return resourceFromAttributes({ [ATTR_SERVICE_NAME]: serviceName })
}

export function initSessionTrace(): void {
  // Kept for backwards compatibility; page-session spans are disabled.
}

function startPageTrace(pathname = window.location.pathname): void {
  if (pageSpan) {
    pageSpan.addEvent("page.unloaded")
    if (!pageSpanEnded) pageSpan.end()
  }

  pagePath = pathname
  const normalizedPathname = pathname.replace(
    /[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}/gi,
    "{id}",
  )
  pageSpan = tracer.startSpan(
    `page: ${normalizedPathname}`,
    { attributes: { "url.path": pathname } },
    ROOT_CONTEXT,
  )
  pageSpanEnded = false
  pageSpan.addEvent("page.loaded")
  setTimeout(() => {
    if (!pageSpan || pageSpanEnded || pagePath !== window.location.pathname) return
    pageSpan.addEvent("page.ready")
    pageSpan.end()
    pageSpanEnded = true
  }, 0)
}

class PageContextManager extends StackContextManager {
  active(): Context {
    const current = super.active()
    if (trace.getSpan(current) || !pageSpan || pageSpanEnded) return current
    return trace.setSpan(current, pageSpan)
  }
}

/** Phase 2: real browser spans (fetch, document load) exported through the
 *  BFF's ingestTracesServerFn — the only escape hatch to Victoria Traces. */
export function initBrowserTracing(
  serviceName = "univents",
  enabled = true,
  ignoredUrls: string[] = [],
): void {
  if (typeof window === "undefined" || !enabled || provider) return

  const exporter = new KeepaliveSpanExporter(
    `${window.location.origin}${TRACES_INGEST_PATH}`,
  )

  const processor = new BatchSpanProcessor({
    exporter,
    maxExportBatchSize: 30,
    scheduledDelayMillis: 5000,
  })

  provider = new TracerProvider({
    resource: browserTracingResource(serviceName),
    spanProcessors: [new ComponentSpanProcessor(processor)],
  })

  // sdk-trace 3.x has no WebTracerProvider.register(): wire what it did by hand
  // (context manager, W3C trace-context + baggage propagation, global provider).
  context.setGlobalContextManager(new PageContextManager().enable())
  propagation.setGlobalPropagator(
    new CompositePropagator({
      propagators: [new W3CTraceContextPropagator(), new W3CBaggagePropagator()],
    }),
  )
  trace.setGlobalTracerProvider(provider)

  initSessionTrace()
  startPageTrace()
  registerInstrumentations({
    instrumentations: [
      new FetchInstrumentation({
        ignoreUrls: [
          new RegExp(escapeRegExp(TRACES_INGEST_PATH)),
          /\/__tsd\//,
          /posthog\.com/,
          /[?&]X-Amz-Signature=/i,
          ...ignoredUrls.map((url) => new RegExp(escapeRegExp(url))),
        ],
        propagateTraceHeaderCorsUrls: [],
        applyCustomAttributesOnSpan: (span, request, result) => {
          const method = request.method ?? "GET"
          const rawUrl = result instanceof Response
            ? result.url
            : request instanceof Request
              ? request.url
              : undefined
          const path = rawUrl
            ? new URL(rawUrl, window.location.origin).pathname
            : undefined
          const serverFunction = path ? getServerFunctionName(path) : undefined
          span.updateName(
            serverFunction
              ? `BFF ${serverFunction}`
              : `HTTP ${method}${path ? ` ${path}` : ""}`,
          )
        },
      }),
    ],
  })
  flushOnPageHide(processor)
}

function flushOnPageHide(processor: BatchSpanProcessor): void {
  const navigate = () => {
    if (window.location.pathname !== pagePath) startPageTrace()
  }

  window.addEventListener("popstate", navigate)
  window.addEventListener("hashchange", navigate)
  const pushState = history.pushState
  const replaceState = history.replaceState
  history.pushState = function (...args) {
    pushState.apply(history, args)
    navigate()
  }
  history.replaceState = function (...args) {
    replaceState.apply(history, args)
    navigate()
  }

  const flush = () => {
    if (pageSpan) {
      pageSpan.addEvent("page.hidden")
      if (!pageSpanEnded) pageSpan.end()
      pageSpanEnded = true
      pageSpan = undefined
    }
    void processor.forceFlush()
  }
  document.addEventListener("visibilitychange", () => {
    if (document.visibilityState === "hidden") void processor.forceFlush()
  })
  window.addEventListener("pagehide", flush)
}

function escapeRegExp(value: string): string {
  return value.replace(/[.*+?^${}()|[\]\\]/g, "\\$&")
}

function getServerFunctionName(path: string): string | undefined {
  const encoded = path.match(/^\/_serverFn\/([^/]+)$/)?.[1]
  if (!encoded) return undefined

  try {
    const base64 = encoded.replace(/-/g, "+").replace(/_/g, "/")
    const decoded = atob(base64.padEnd(Math.ceil(base64.length / 4) * 4, "="))
    const payload = JSON.parse(decoded) as { export?: unknown }
    return typeof payload.export === "string"
      ? payload.export.replace(/_createServerFn_handler$/, "")
      : "server-function"
  } catch {
    return "server-function"
  }
}
