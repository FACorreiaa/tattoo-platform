import type { UseMutationResult } from "@tanstack/react-query";
import { useMutation } from "@tanstack/react-query";
import { useCallback } from "react";

import { useSingleFlight } from "@/lib/useSingleFlight.ts";

import type { CopiedLink } from "./clientLink.ts";
import { copyPersonalLink } from "./clientLink.ts";

interface CopyPersonalLink {
  /** How the last copy went: `data` is the link and whether it reached the clipboard. */
  copy: UseMutationResult<CopiedLink, Error, Promise<CopiedLink>>;
  /** The press handler of "Copiar link pessoal". A second press while one is on its way does nothing. */
  press: () => void;
}

/**
 * "Copiar link pessoal" for one client, wherever the button sits (the client page, the fading list): each
 * press mints a new link and copies it. The mint starts inside the press itself, so the clipboard write
 * is the user's own gesture (`copyPersonalLink`). `onPress` runs first, on a press that goes ahead.
 */
function useCopyPersonalLink(clientId: string, onPress?: () => void): CopyPersonalLink {
  const copy = useMutation({ mutationFn: (pending: Promise<CopiedLink>) => pending, retry: false });
  const flight = useSingleFlight();
  const { mutate } = copy;
  const press = useCallback(() => {
    if (!flight.begin()) {
      return;
    }
    onPress?.();
    // Started here, inside the press, so the clipboard write is the user's own gesture.
    mutate(copyPersonalLink(clientId), { onSettled: flight.end });
  }, [clientId, flight, mutate, onPress]);
  return { copy, press };
}

export type { CopyPersonalLink };
export { useCopyPersonalLink };
