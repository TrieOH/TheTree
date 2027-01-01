/** The API exposes deliveries per endpoint. Keep successful checks if another fails. */
export async function checkEndpoints<T>(
  endpoints: readonly T[],
  failed: (endpoint: T) => Promise<boolean>,
  signal?: AbortSignal,
) {
  const failures = new Set<T>();
  let incomplete = false;
  let next = 0;
  async function worker() {
    while (next < endpoints.length) {
      signal?.throwIfAborted();
      const endpoint = endpoints[next++];
      try {
        if (await failed(endpoint)) failures.add(endpoint);
      } catch {
        signal?.throwIfAborted();
        incomplete = true;
      }
    }
  }
  await Promise.all(
    Array.from({ length: Math.min(4, endpoints.length) }, worker),
  );
  return {
    failing: endpoints.filter((item) => failures.has(item)),
    incomplete,
  };
}
