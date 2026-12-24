import type { ReactElement, ReactNode, RefObject } from "react";
import { useCallback, useState } from "react";

import { Dialog, DialogContent, DialogHeader, DialogTitle, DialogTrigger } from "@/components/ui/dialog.tsx";

interface ModalDialogProps {
  /** The dialog's title, its accessible name too. */
  title: string;
  /** The content, given `close` so an action can shut the dialog once it is done. */
  children: (close: () => void) => ReactNode;
  /** The control that opens it (a `Button`); it gets `aria-expanded` and focus back on close. */
  trigger?: ReactElement | undefined;
  /** The corner close button's accessible name, from Paraglide. Without it there is no close button. */
  closeLabel?: string | undefined;
  /** The content has a part that scrolls by itself (`min-h-0 overflow-y-auto`), so the title and the close button stay. */
  hasScrollingPart?: boolean | undefined;
  /** Something it asked for is on its way: until then only `children`'s `close` shuts it. */
  isBusy?: boolean | undefined;
  /** Controlled: open state and its changes. Leave both out to let the trigger open it. */
  isOpen?: boolean | undefined;
  onOpenChange?: ((isOpen: boolean) => void) | undefined;
  /**
   * What takes focus when the dialog closes, for a dialog opened by something that is gone by then (a
   * menu item). With a `trigger`, leave it out.
   */
  returnFocusRef?: RefObject<HTMLElement | null> | undefined;
}

/**
 * The shadcn (Radix) dialog (DESIGN.md sections 6 and 11): `popover`, a 1 px `input` border, `shadow-lg`
 * and `radius-lg`, over the `scrim`. It traps focus, closes on Escape or a press outside, and gives focus
 * back to what opened it. On a phone it sits at the bottom, within thumb reach.
 */
function ModalDialog({
  title,
  children,
  trigger,
  closeLabel,
  hasScrollingPart = false,
  isBusy = false,
  isOpen,
  onOpenChange,
  returnFocusRef,
}: ModalDialogProps): ReactElement {
  const [ownOpen, setOwnOpen] = useState(false);
  const open = isOpen ?? ownOpen;
  const change = useCallback(
    (next: boolean) => {
      if (isOpen === undefined) {
        setOwnOpen(next);
      }
      onOpenChange?.(next);
    },
    [isOpen, onOpenChange],
  );
  const close = useCallback(() => {
    change(false);
  }, [change]);
  const leave = useCallback(
    (next: boolean) => {
      if (next || !isBusy) {
        change(next);
      }
    },
    [change, isBusy],
  );
  const giveFocusBack = useCallback(
    (event: Event) => {
      event.preventDefault();
      returnFocusRef?.current?.focus();
    },
    [returnFocusRef],
  );
  return (
    <Dialog open={open} onOpenChange={leave}>
      {trigger === undefined ? undefined : <DialogTrigger asChild>{trigger}</DialogTrigger>}
      {/* The title names the dialog; the content says the rest, so there is no separate description. */}
      <DialogContent
        aria-describedby={undefined}
        closeLabel={closeLabel}
        isCloseDisabled={isBusy}
        // A grid's rows are as tall as their content; a column's parts give way to its height.
        className={hasScrollingPart ? "flex flex-col" : undefined}
        onCloseAutoFocus={returnFocusRef === undefined ? undefined : giveFocusBack}
      >
        <DialogHeader>
          <DialogTitle>{title}</DialogTitle>
        </DialogHeader>
        {children(close)}
      </DialogContent>
    </Dialog>
  );
}

export type { ModalDialogProps };
export { ModalDialog };
