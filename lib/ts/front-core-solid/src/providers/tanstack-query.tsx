import { MutationObserver, QueryClient, QueryObserver, type MutationObserverOptions, type QueryObserverOptions } from "@tanstack/query-core"
import { createComponent, createContext, createEffect, createMemo, createSignal, onCleanup, useContext, untrack, type Accessor, type ParentProps } from "solid-js"

const QueryClientContext = createContext<QueryClient>()

export { QueryClient }

export interface QueryClientConfig {
  staleTime?: number
  maxRetries?: number
  onError?: (error: unknown) => void
}

export class QueryError extends Error {
  readonly envelope: { code?: number; message: string }

  constructor(message: string, code?: number) {
    super(message)
    this.name = "QueryError"
    this.envelope = { message, code }
  }
}

export function queryError(message: string, code?: number) {
  return new QueryError(message, code)
}

function retryQuery(failureCount: number, error: unknown) {
  const value = error as {
    code?: number
    envelope?: { code?: number }
  }
  const code = value?.envelope?.code ?? value?.code
  return !(typeof code === "number" && code >= 400 && code < 500) && failureCount < 3
}

export function createQueryClient(config?: QueryClientConfig) {
  return new QueryClient({
    defaultOptions: {
      queries: {
        staleTime: config?.staleTime ?? 1000 * 60 * 5,
        retry: config?.maxRetries === undefined ? retryQuery : config.maxRetries,
      },
      mutations: { onError: config?.onError },
    },
  })
}

export function TanStackQueryProvider(props: {
  client: QueryClient
  children: ParentProps["children"]
}) {
  return createComponent(QueryClientContext, {
    value: props.client,
    get children() {
      return props.children
    },
  })
}

export function useQueryClient() {
  const client = useContext(QueryClientContext)
  if (!client) throw new Error("useQueryClient must be used inside <TanStackQueryProvider>")
  return client
}

export function useMutation<TData, TError = Error, TVariables = void>(
  options: Omit<MutationObserverOptions<TData, TError, TVariables>, "mutationKey">,
) {
  const client = useQueryClient()
  const observer = untrack(() => new MutationObserver<TData, TError, TVariables>(client, options))
  const [state, setState] = createSignal(untrack(() => observer.getCurrentResult()), { ownedWrite: true })
  const unsubscribe = untrack(() => observer.subscribe((result) => setState(() => result)))
  onCleanup(() => unsubscribe())
  return {
    mutateAsync: (variables: TVariables) => observer.mutate(variables),
    result: state,
  }
}

export function useQuery<TData, TError = Error>(
  options: QueryObserverOptions<TData, TError> | Accessor<QueryObserverOptions<TData, TError>>,
) {
  const client = useQueryClient()
  const isFn = typeof options === "function"
  const resolvedOptions = createMemo(() => ({
    ...client.defaultQueryOptions(
      isFn ? (options as Accessor<QueryObserverOptions<TData, TError>>)() : options,
    ),
    _optimisticResults: "optimistic" as const,
  }), { name: "useQuery.options" })
  const observer = untrack(() => new QueryObserver<TData, TError>(client, resolvedOptions()))
  const [state, setState] = createSignal(untrack(() => observer.getCurrentResult()), { ownedWrite: true })
  const unsubscribe = untrack(() => observer.subscribe((result) => setState(() => result)))

  const result = createMemo(() => {
    state() // Cache/fetch notifications invalidate this result.
    observer.getOptimisticResult(resolvedOptions())
    return observer.getCurrentResult()
  }, { name: "useQuery.result" })

  if (isFn) {
    createEffect(
      resolvedOptions,
      (next) => untrack(() => observer.setOptions(next)),
    )
  }

  onCleanup(() => unsubscribe())
  return result
}

export interface Page<T> {
  items: T[]
  next_cursor: string | null
}

/**
 * A list the API gives one page at a time, with the cursor of the next one.
 * The API can't go back, so this keeps the cursor of every page opened.
 *
 * The page on screen stays there until the next one arrives; pass
 * `placeholderData: undefined` to have none meanwhile. Any change in what
 * `options` asks for (a filter, a search) goes back to the first page.
 */
export function usePagedQuery<T>(
  options: (cursor?: string) => QueryObserverOptions<Page<T>, Error>,
) {
  const client = useQueryClient()
  const list = createMemo(() => JSON.stringify(options().queryKey), { name: "usePagedQuery.list" })
  // The last one is on screen. The first page has none.
  const [cursors, setCursors] = createSignal<string[]>(() => {
    list()
    return []
  }, { name: "usePagedQuery.cursors" })
  const query = useQuery<Page<T>>(() => ({
    placeholderData: (previous: Page<T> | undefined) => previous,
    ...options(cursors().at(-1)),
  }))
  // The page being replaced has the cursor of the one already asked for.
  const nextCursor = () => (query().isPlaceholderData ? undefined : query().data?.next_cursor)
  const page = () => cursors().length + 1
  /** Any page before, or the next one. */
  const goTo = (target: number) => {
    const opened = cursors()
    if (target <= opened.length) return void setCursors(opened.slice(0, Math.max(0, target - 1)))
    const cursor = nextCursor()
    if (cursor && target > page()) setCursors([...opened, cursor])
  }
  return {
    query,
    items: () => query().data?.items ?? [],
    /** What is on screen is about to be replaced. */
    turning: () => query().isPlaceholderData,
    page,
    hasNext: () => Boolean(nextCursor()),
    goTo,
    next: () => goTo(page() + 1),
    previous: () => goTo(page() - 1),
    /** For when the person is about to ask for the next page. */
    warmNext: () => {
      const cursor = nextCursor()
      // A failure is for the page to show, once it is opened.
      if (cursor) client.query(options(cursor)).catch(() => undefined)
    },
  }
}

export type PagedQuery<T = unknown> = ReturnType<typeof usePagedQuery<T>>
