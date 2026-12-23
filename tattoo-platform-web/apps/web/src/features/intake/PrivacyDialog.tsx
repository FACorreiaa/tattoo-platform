import type { ReactElement, RefObject } from "react";

import { m } from "@/paraglide/messages.js";
import { ModalDialog } from "@/ui/Dialog.tsx";

interface PrivacyDialogProps {
  /** The studio's own words: plain text, with its line breaks. */
  text: string;
  isOpen: boolean;
  onOpenChange: (isOpen: boolean) => void;
  /** The button that opened it: focus goes back to it on closing. */
  returnFocusRef: RefObject<HTMLButtonElement | null>;
}

/** The studio's privacy text. A long one scrolls by itself, so that the title and the close button stay. */
function PrivacyDialog({ text, isOpen, onOpenChange, returnFocusRef }: PrivacyDialogProps): ReactElement {
  return (
    <ModalDialog
      hasScrollingPart
      title={m.intake_privacy()}
      closeLabel={m.common_close()}
      isOpen={isOpen}
      onOpenChange={onOpenChange}
      returnFocusRef={returnFocusRef}
    >
      {() => (
        <section
          aria-label={m.intake_privacy()}
          // A keyboard scrolls only what has focus.
          // oxlint-disable-next-line jsx-a11y/no-noninteractive-tabindex
          tabIndex={0}
          // Down into the dialog's padding, so that a line cut by its edge says there is more.
          className="-mb-4 min-h-0 overflow-y-auto pb-4 text-base wrap-anywhere whitespace-pre-line"
        >
          {text}
        </section>
      )}
    </ModalDialog>
  );
}

export { PrivacyDialog };
