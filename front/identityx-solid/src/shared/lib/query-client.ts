import { QueryClient } from "@trieoh/front-core-solid";

export const appQueryClient = new QueryClient({
  defaultOptions: {
    queries: {
      staleTime: 1000 * 60 * 5,
      gcTime: 1000 * 60 * 30,
      retry: (failureCount, error) => {
        const status = (error as { status?: number })?.status;
        return (
          !(typeof status === "number" && status >= 400 && status < 500) &&
          failureCount < 1
        );
      },
    },
  },
});
