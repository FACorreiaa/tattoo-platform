import type { UseMutationResult } from "@tanstack/react-query";
import { useMutation, useQueryClient } from "@tanstack/react-query";
import { useNavigate } from "@tanstack/react-router";

import { api } from "@/lib/api.ts";

/**
 * Ends the session: `POST /auth/logout`, then `/login`, then an empty cache. It leaves for `/login`
 * even if the request fails, and clears the cache only once the console has unmounted, so nothing
 * refetches on the way out.
 */
function useSignOut(): UseMutationResult<void, Error, void> {
  const queryClient = useQueryClient();
  const navigate = useNavigate();
  return useMutation({
    mutationFn: async () => {
      await api.POST("/auth/logout");
    },
    onSettled: async () => {
      await navigate({ to: "/login" });
      queryClient.clear();
    },
  });
}

export { useSignOut };
