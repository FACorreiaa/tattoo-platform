import type { ReactElement, ReactNode } from "react";
import { Dialog, Heading, Modal, ModalOverlay } from "react-aria-components";

interface ModalDialogProps {
  /** The dialog's title, its accessible name too. */
  title: string;
  /** The content, given `close` so an action can shut the dialog once it is done. */
  children: (close: () => void) => ReactNode;
  /** Controlled: open state and its changes. Leave both out inside a React Aria `DialogTrigger`. */
  isOpen?: boolean | undefined;
  onOpenChange?: ((isOpen: boolean) => void) | undefined;
}

/**
 * A React Aria modal dialog (DESIGN.md sections 6 and 11): `surface-overlay`, a 1 px `line-strong`
 * border, `shadow-overlay` and `radius-lg`, over the `scrim`. It traps focus, closes on Escape or a press
 * outside, and gives focus back to what opened it. On a phone it sits at the bottom, within thumb reach.
 */
function ModalDialog({ title, children, isOpen, onOpenChange }: ModalDialogProps): ReactElement {
  return (
    <ModalOverlay
      isDismissable
      {...(isOpen === undefined ? {} : { isOpen })}
      {...(onOpenChange === undefined ? {} : { onOpenChange })}
      className="fixed inset-0 z-30 flex items-end justify-center bg-scrim p-4 data-entering:animate-fade-in data-exiting:animate-fade-out sm:items-center"
    >
      <Modal className="max-h-full w-full max-w-md overflow-y-auto rounded-lg border border-line-strong bg-surface-overlay text-fg shadow-overlay">
        <Dialog className="flex flex-col gap-6 p-6">
          {({ close }) => (
            <>
              <Heading slot="title" className="text-xl font-semibold text-balance">
                {title}
              </Heading>
              {children(close)}
            </>
          )}
        </Dialog>
      </Modal>
    </ModalOverlay>
  );
}

export type { ModalDialogProps };
export { ModalDialog };
