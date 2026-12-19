import { QueryClient } from "@trieoh/front-core-solid";
import { httpStatus } from "@/features/admin/shell/errors";

export const appQueryClient = new QueryClient({
  defaultOptions: {
    queries: {
      staleTime: 1000 * 60 * 5,
      gcTime: 1000 * 60 * 30,
      retry: (failureCount, error) => {
        const status = httpStatus(error);
        return !(status && status >= 400 && status < 500) && failureCount < 1;
      },
    },
  },
});
