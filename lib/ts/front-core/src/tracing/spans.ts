// Keep the SDK and exporters out of clients that only annotate operations.
import { context, propagation, SpanStatusCode, trace } from "@opentelemetry/api"

const tracer = trace.getTracer("trieoh-front")

/** Propagates only the currently active operation; no page-session span is used. */
export function getTraceparent(): string {
  if (!trace.getSpan(context.active())) return ""

  const headers: Record<string, string> = {}
  propagation.inject(context.active(), headers)
  return headers.traceparent ?? ""
}

export function setActiveSpanAttributes(
  attributes: Record<string, string | number | boolean>,
): void {
  trace.getSpan(context.active())?.setAttributes(attributes)
}

export function addActiveSpanEvent(
  name: string,
  attributes?: Record<string, string | number | boolean>,
): void {
  trace.getSpan(context.active())?.addEvent(name, attributes)
}

export async function withSpan<T>(
  name: string,
  fn: () => Promise<T> | T,
): Promise<T> {
  const span = tracer.startSpan(name)
  const spanContext = trace.setSpan(context.active(), span)
  const startedAt = performance.now()
  span.addEvent("operation.started")
  try {
    const result = await context.with(spanContext, fn)
    span.setAttribute("operation.duration_ms", performance.now() - startedAt)
    span.setAttribute("operation.outcome", "success")
    span.addEvent("operation.completed")
    return result
  } catch (error) {
    const normalized = error instanceof Error ? error : new Error(String(error))
    span.recordException(normalized)
    span.setAttribute("operation.duration_ms", performance.now() - startedAt)
    span.setAttribute("operation.outcome", "failure")
    span.addEvent("operation.failed", { message: normalized.message })
    span.setStatus({ code: SpanStatusCode.ERROR, message: normalized.message })
    throw error
  } finally {
    span.end()
  }
}

export function recordCompletedSpan(
  name: string,
  startedAt: number,
  attributes: Record<string, string | number | boolean>,
  error?: unknown,
): void {
  const endedAt = Date.now()
  const span = tracer.startSpan(name, { startTime: startedAt, attributes })
  span.setAttribute("operation.duration_ms", endedAt - startedAt)
  if (error === undefined) {
    span.setAttribute("operation.outcome", "success")
    span.addEvent("operation.completed")
  } else {
    const normalized = error instanceof Error ? error : new Error(String(error))
    span.recordException(normalized)
    span.setAttribute("operation.outcome", "failure")
    span.addEvent("operation.failed", { message: normalized.message })
    span.setStatus({ code: SpanStatusCode.ERROR, message: normalized.message })
  }
  span.end(endedAt)
}
