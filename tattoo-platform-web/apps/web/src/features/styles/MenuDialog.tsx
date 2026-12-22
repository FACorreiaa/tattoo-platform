import type { ReactElement, ReactNode, RefObject } from "react";
import { useCallback } from "react";

import { m } from "@/paraglide/messages.js";
import { ModalDialog } from "@/ui/Dialog.tsx";

/** A dialog opened from an actions menu: whether it is open, and the menu's button, which gets focus back. */
interface DialogControl {
  isOpen: boolean;
  onClose: () => void;
  returnFocusRef: RefObject<HTMLButtonElement | null>;
}

interface MenuDialogProps extends DialogControl {
  title: string;
  children: (close: () => void) => ReactNode;
}

/** A dialog that lives beside the menu that opens it: it only ever closes itself. */
function MenuDialog({ title, isOpen, onClose, returnFocusRef, children }: MenuDialogProps): ReactElement {
  const change = useCallback(
    (open: boolean) => {
      if (!open) {
        onClose();
      }
    },
    [onClose],
  );
  return (
    <ModalDialog
      title={title}
      isOpen={isOpen}
      onOpenChange={change}
      returnFocusRef={returnFocusRef}
      closeLabel={m.common_close()}
    >
      {children}
    </ModalDialog>
  );
}

export type { DialogControl };
export { MenuDialog };
