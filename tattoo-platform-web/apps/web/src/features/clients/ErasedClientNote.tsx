import type { ReactElement } from "react";
import { useEffect, useMemo } from "react";

import { m } from "@/paraglide/messages.js";

import { erasedClientNote, forgetErasedClient } from "./erasedClient.ts";

function takeFocus(words: HTMLElement | null): void {
  words?.focus();
}

/**
 * "Cliente eliminado.", on the list that the client's page just gave way to, and what is left for the
 * studio to do by hand. It takes focus: the button that had it is gone.
 */
function ErasedClientNote(): ReactElement | undefined {
  const left = useMemo(() => erasedClientNote(), []);
  useEffect(forgetErasedClient, []);
  return left === undefined ? undefined : (
    <div
      ref={takeFocus}
      tabIndex={-1}
      className="flex max-w-(--container-prose) flex-col gap-2 text-base text-foreground"
    >
      <p>{m.client_erased()}</p>
      {left > 0 ? <p>{m.client_erased_calendar({ count: String(left) })}</p> : undefined}
    </div>
  );
}

export { ErasedClientNote };
