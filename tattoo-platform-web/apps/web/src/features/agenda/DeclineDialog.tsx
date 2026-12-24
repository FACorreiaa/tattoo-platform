import type { ReactElement, RefObject } from "react";
import { useCallback, useState } from "react";

import { m } from "@/paraglide/messages.js";
import { ModalDialog } from "@/ui/Dialog.tsx";

import type { DeclineFormProps } from "./DeclineForm.tsx";
import { DeclineForm } from "./DeclineForm.tsx";

interface DeclineDialogProps extends Omit<DeclineFormProps, "close" | "onBusy"> {
  isOpen: boolean;
  onOpenChange: (isOpen: boolean) => void;
  /** The row's button that opened it. */
  openerRef: RefObject<HTMLElement | null>;
}

/**
 * The dialog of the list, kept outside its rows: a request that leaves the list meanwhile does not take what is
 * being typed with it. Left, it gives focus back to its row's button; answered, that button is gone.
 */
function DeclineDialog({ isOpen, onOpenChange, openerRef, ...form }: DeclineDialogProps): ReactElement {
  const { request, when, fateOf, onDeclined, onOver } = form;
  const [isBusy, setIsBusy] = useState(false);
  const content = useCallback(
    (close: () => void) => (
      <DeclineForm
        key={request.id}
        request={request}
        when={when}
        fateOf={fateOf}
        onDeclined={onDeclined}
        onOver={onOver}
        onBusy={setIsBusy}
        close={close}
      />
    ),
    [fateOf, onDeclined, onOver, request, when],
  );
  return (
    <ModalDialog
      title={m.request_decline_title()}
      isOpen={isOpen}
      isBusy={isBusy}
      onOpenChange={onOpenChange}
      returnFocusRef={openerRef}
      closeLabel={m.common_close()}
    >
      {content}
    </ModalDialog>
  );
}

export { DeclineDialog };
