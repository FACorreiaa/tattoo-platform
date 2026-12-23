import type { ReactElement } from "react";
import { useCallback, useMemo } from "react";

import { m } from "@/paraglide/messages.js";
import { Button } from "@/ui/Button.tsx";
import { ModalDialog } from "@/ui/Dialog.tsx";

interface DeleteIntakeDialogProps {
  /** Whose request it is, said back before it goes. */
  name: string;
  isPending: boolean;
  /** Another change of the request is on its way: only one is sent at a time. */
  isDisabled: boolean;
  onConfirm: () => void;
}

function ConfirmDelete({
  name,
  onConfirm,
  close,
}: Omit<DeleteIntakeDialogProps, "isDisabled" | "isPending"> & { close: () => void }): ReactElement {
  // Closed at once: the card's own button says that it is on its way, and the card what came of it.
  const confirm = useCallback(() => {
    close();
    onConfirm();
  }, [close, onConfirm]);
  return (
    <>
      <p className="text-base wrap-anywhere text-muted-foreground">{m.inbox_delete_body({ name })}</p>
      <div className="flex flex-wrap justify-end gap-3">
        <Button variant="ghost" onPress={close}>
          {m.common_cancel()}
        </Button>
        <Button variant="primary" onPress={confirm}>
          {m.inbox_delete_confirm()}
        </Button>
      </div>
    </>
  );
}

/** "Eliminar pedido", then a dialog that asks first: the request goes with its contacts and images, for good. */
function DeleteIntakeDialog({ name, isPending, isDisabled, onConfirm }: DeleteIntakeDialogProps): ReactElement {
  const content = useCallback(
    (close: () => void) => <ConfirmDelete name={name} onConfirm={onConfirm} close={close} />,
    [name, onConfirm],
  );
  const trigger = useMemo(
    () => (
      <Button isPending={isPending} isDisabled={isDisabled}>
        {m.inbox_delete()}
      </Button>
    ),
    [isDisabled, isPending],
  );
  return (
    <ModalDialog title={m.inbox_delete_title()} trigger={trigger} closeLabel={m.common_close()}>
      {content}
    </ModalDialog>
  );
}

export type { DeleteIntakeDialogProps };
export { DeleteIntakeDialog };
