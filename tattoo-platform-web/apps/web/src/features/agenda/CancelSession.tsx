import type { ReactElement } from "react";
import { useCallback, useMemo } from "react";

import { m } from "@/paraglide/messages.js";
import { Button } from "@/ui/Button.tsx";
import { ModalDialog } from "@/ui/Dialog.tsx";

interface CancelSessionProps {
  /** Whose session it is and when, said back before it goes. */
  name: string;
  when: string;
  isPending: boolean;
  onConfirm: () => void;
}

function ConfirmCancel({
  name,
  when,
  onConfirm,
  close,
}: Omit<CancelSessionProps, "isPending"> & { close: () => void }): ReactElement {
  // Closed at once: the page's own button says that it is on its way, and the page what came of it.
  const confirm = useCallback(() => {
    close();
    onConfirm();
  }, [close, onConfirm]);
  return (
    <>
      <p className="text-base wrap-anywhere text-muted-foreground">{m.session_cancel_body({ name, when })}</p>
      <div className="flex flex-wrap justify-end gap-3">
        <Button variant="ghost" onPress={close}>
          {m.session_cancel_back()}
        </Button>
        <Button variant="primary" onPress={confirm}>
          {m.session_cancel()}
        </Button>
      </div>
    </>
  );
}

/** "Cancelar sessão", then a dialog that asks first: a cancelled session does not come back. */
function CancelSession({ name, when, isPending, onConfirm }: CancelSessionProps): ReactElement {
  const content = useCallback(
    (close: () => void) => <ConfirmCancel name={name} when={when} onConfirm={onConfirm} close={close} />,
    [name, onConfirm, when],
  );
  const trigger = useMemo(() => <Button isPending={isPending}>{m.session_cancel()}</Button>, [isPending]);
  return (
    <ModalDialog title={m.session_cancel_title()} trigger={trigger} closeLabel={m.common_close()}>
      {content}
    </ModalDialog>
  );
}

export { CancelSession };
