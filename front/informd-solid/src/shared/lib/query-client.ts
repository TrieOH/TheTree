import { QueryClient } from "@trieoh/front-core-solid";

/** HTTP status of a failed request (ApiError carries it in `envelope.code`). */
export function httpStatus(error: unknown): number | undefined {
  const value = error as { code?: unknown; envelope?: { code?: unknown } } | null;
  const code = value?.envelope?.code ?? value?.code;
  return typeof code === "number" ? code : undefined;
}

/** Message of a failed request, falling back to `fallback`. */
export function errorMessage(error: unknown, fallback = "Something went wrong"): string {
  const value = error as { message?: unknown; envelope?: { message?: unknown } } | null;
  const message = value?.envelope?.message ?? value?.message;
  return typeof message === "string" && message ? message : fallback;
}

export const appQueryClient = new QueryClient({
  defaultOptions: {
    queries: {
      staleTime: 0,
      gcTime: 1000 * 60 * 30,
      // A 4xx is a definitive answer; anything else gets up to three tries.
      retry: (failureCount, error) => {
        const status = httpStatus(error);
        if (status !== undefined && status >= 400 && status < 500) return false;
        return failureCount < 3;
      },
      refetchOnWindowFocus: true,
      refetchOnReconnect: true,
    },
  },
});
