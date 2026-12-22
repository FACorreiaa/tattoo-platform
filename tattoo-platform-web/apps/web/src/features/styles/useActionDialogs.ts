import type { RefObject } from "react";
import { useCallback, useRef, useState } from "react";

import type { ActionKind } from "./ActionsMenu.tsx";

interface ActionDialogs {
  /** The dialog that is open, if one is. */
  open: ActionKind | undefined;
  show: (kind: ActionKind) => void;
  close: () => void;
  /** The actions button. */
  triggerRef: RefObject<HTMLButtonElement | null>;
}

/** The state shared by an actions menu and the dialogs beside it. */
function useActionDialogs(): ActionDialogs {
  const [open, setOpen] = useState<ActionKind>();
  const triggerRef = useRef<HTMLButtonElement>(null);
  const close = useCallback(() => {
    setOpen(undefined);
  }, []);
  return { open, show: setOpen, close, triggerRef };
}

export { useActionDialogs };
