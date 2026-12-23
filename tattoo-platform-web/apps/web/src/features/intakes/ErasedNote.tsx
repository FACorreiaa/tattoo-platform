import type { ReactElement } from "react";
import { useEffect, useMemo } from "react";

import { m } from "@/paraglide/messages.js";

import { forgetErased, isErasedNoteDue } from "./erasedNote.ts";

function takeFocus(words: HTMLElement | null): void {
  words?.focus();
}

/** "Pedido eliminado.", on the inbox that a card just gave way to. It takes focus: the button that had it is gone. */
function ErasedNote(): ReactElement | undefined {
  const isDue = useMemo(() => isErasedNoteDue(), []);
  useEffect(forgetErased, []);
  return isDue ? (
    <p ref={takeFocus} tabIndex={-1} className="text-sm text-muted-foreground">
      {m.inbox_deleted()}
    </p>
  ) : undefined;
}

export { ErasedNote };
