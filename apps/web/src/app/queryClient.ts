import { MutationCache, QueryCache, QueryClient } from "@tanstack/react-query";
import { ApiError } from "@/shared/api/client";
import { sessionKey } from "@/features/session/api";

/**
 * Creates the application's query cache. Any 401 means the session ended, so
 * the cached session is cleared and the router sends the user to sign in.
 */
export function createQueryClient(): QueryClient {
  const client: QueryClient = new QueryClient({
    queryCache: new QueryCache({ onError: endSessionOnUnauthorized }),
    mutationCache: new MutationCache({ onError: endSessionOnUnauthorized }),
    defaultOptions: {
      queries: {
        staleTime: 30_000,
        refetchOnWindowFocus: true,
        retry: (failureCount, error) => !(error instanceof ApiError && error.status < 500) && failureCount < 2,
      },
    },
  });

  function endSessionOnUnauthorized(error: unknown) {
    if (error instanceof ApiError && error.isUnauthorized) {
      client.setQueryData(sessionKey, null);
    }
  }

  return client;
}
