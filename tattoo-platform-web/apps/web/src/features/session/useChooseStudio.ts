import type { UseMutationResult } from "@tanstack/react-query";
import { useMutation, useQueryClient } from "@tanstack/react-query";

import { apiClient } from "@/lib/api.ts";

import { ME_QUERY_KEY } from "./useMe.ts";

/**
 * Makes a studio the session's active one (`PUT /me/active-tenant`), then reloads `/me`. The mutation
 * stays pending until `/me` is back, so the pressed button spins until the console opens.
 */
function useChooseStudio(): UseMutationResult<void, Error, string> {
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: async (slug: string) => {
      const { response } = await apiClient.PUT("/me/active-tenant", { body: { slug } });
      if (!response.ok) {
        throw new Error(`PUT /me/active-tenant answered ${response.status}`);
      }
    },
    onSuccess: () => queryClient.invalidateQueries({ queryKey: ME_QUERY_KEY }),
  });
}

export { useChooseStudio };
