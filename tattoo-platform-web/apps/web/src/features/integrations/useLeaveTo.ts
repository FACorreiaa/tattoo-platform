import type { QueryKey } from "@tanstack/react-query";
import { useMutation, useQueryClient } from "@tanstack/react-query";
import { useCallback, useEffect, useState } from "react";

import { useRecheckWhenLost } from "@/features/campaigns/useRecheckWhenLost.ts";

interface LeaveToOptions {
  /** Asks for the address to go to. */
  start: () => Promise<string>;
  /** The connection's. */
  queryKey: QueryKey;
  onError: (failure: unknown) => void;
}

interface LeaveTo {
  leave: () => void;
  /** The address is on its way, or the browser is on its way to it. */
  isPending: boolean;
  /** Why there was no address; null when nothing failed. */
  error: unknown;
}

/**
 * Sends this tab to a vendor's page to connect. It stays pending until the page is gone: a second address would make
 * the first one useless.
 */
function useLeaveTo({ start, queryKey, onError }: LeaveToOptions): LeaveTo {
  const queryClient = useQueryClient();
  const [isLeaving, setIsLeaving] = useState(false);
  const { mutate, isPending, error } = useMutation({
    mutationFn: start,
    onSuccess: (url) => {
      setIsLeaving(true);
      globalThis.location.assign(url);
    },
    onError,
  });
  useRecheckWhenLost(error);
  useEffect(() => {
    // Back from there, a phone can show the page as it was put away, and what it says may be over.
    const back = ({ persisted }: PageTransitionEvent): void => {
      if (persisted) {
        setIsLeaving(false);
        void queryClient.invalidateQueries({ queryKey });
      }
    };
    globalThis.addEventListener("pageshow", back);
    return () => {
      globalThis.removeEventListener("pageshow", back);
    };
  }, [queryClient, queryKey]);
  const leave = useCallback(() => {
    mutate();
  }, [mutate]);
  return { leave, isPending: isPending || isLeaving, error };
}

export { useLeaveTo };
