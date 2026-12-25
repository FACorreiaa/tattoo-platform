import { useMutation, useQueryClient } from "@tanstack/react-query";

import { useRecheckWhenLost } from "@/features/campaigns/useRecheckWhenLost.ts";
import { isStudioSwitch } from "@/lib/apiFailure.ts";

import { crosspostFailureMessage, crosspostQuery, isOutdated, sendToInstagram } from "./instagramQueries.ts";

interface SendToInstagram {
  send: (caption: string) => void;
  isPending: boolean;
  failure: string | undefined;
}

/** Sends a post, and shows what the API says of it. A refusal that says it changed shows it as it is now. */
function useSendToInstagram(studioSlug: string, postId: string, onSent: () => void): SendToInstagram {
  const queryClient = useQueryClient();
  const { queryKey } = crosspostQuery(studioSlug, postId);
  const { mutate, isPending, error } = useMutation({
    mutationFn: (caption: string) => sendToInstagram(postId, caption),
    onSuccess: async (view) => {
      await queryClient.cancelQueries({ queryKey });
      queryClient.setQueryData(queryKey, view);
      onSent();
    },
    onError: (failure) => {
      if (isOutdated(failure)) {
        void queryClient.invalidateQueries({ queryKey });
      }
    },
  });
  useRecheckWhenLost(error);
  return {
    send: mutate,
    isPending,
    failure: error === null || isStudioSwitch(error) ? undefined : crosspostFailureMessage(error),
  };
}

export type { SendToInstagram };
export { useSendToInstagram };
