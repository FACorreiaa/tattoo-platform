import type { UseMutationResult } from "@tanstack/react-query";
import { useMutation, useQueryClient } from "@tanstack/react-query";
import { useNavigate } from "@tanstack/react-router";

import { apiClient } from "@/lib/api.ts";

const UNAUTHORIZED = 401;

/**
 * Ends the session: `POST /auth/logout`, then `/login`, then an empty cache, cleared only once the
 * console has unmounted so nothing refetches on the way out. The cookie is HttpOnly, so only the
 * server can end the session: a failed request (5xx, no network) leaves the person where they are,
 * with the error, instead of showing a login page over a live session on a shared device. A 401
 * means the session was already gone, which is the outcome they asked for.
 */
function useSignOut(): UseMutationResult<void, Error, void> {
  const queryClient = useQueryClient();
  const navigate = useNavigate();
  return useMutation({
    mutationFn: async () => {
      const { response } = await apiClient.POST("/auth/logout");
      if (!response.ok && response.status !== UNAUTHORIZED) {
        throw new Error(`logout answered ${response.status}`);
      }
    },
    onSuccess: async () => {
      await navigate({ to: "/login" });
      queryClient.clear();
    },
  });
}

export { useSignOut };
