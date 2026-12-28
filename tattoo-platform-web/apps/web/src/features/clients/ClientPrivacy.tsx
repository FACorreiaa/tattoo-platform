import type { ReactElement } from "react";
import { useCallback, useMemo } from "react";

import { m } from "@/paraglide/messages.js";
import { Button } from "@/ui/Button.tsx";
import { ModalDialog } from "@/ui/Dialog.tsx";
import { ErrorNote } from "@/ui/ErrorNote.tsx";

import { useClientPrivacy } from "./useClientPrivacy.ts";

interface ConfirmEraseProps {
  /** Whose data it is, said back before it goes. */
  name: string;
  onConfirm: () => void;
  close: () => void;
}

function ConfirmErase({ name, onConfirm, close }: ConfirmEraseProps): ReactElement {
  // Closed at once: the page's own button says that it is on its way, and the page what came of it.
  const confirm = useCallback(() => {
    close();
    onConfirm();
  }, [close, onConfirm]);
  return (
    <>
      <div className="flex flex-col gap-3 text-base wrap-anywhere text-muted-foreground">
        <p>{m.client_erase_body({ name })}</p>
        <p>{m.client_erase_totals()}</p>
        <p>{m.client_erase_export_first()}</p>
      </div>
      <div className="flex flex-wrap justify-end gap-3">
        <Button variant="ghost" onPress={close}>
          {m.common_cancel()}
        </Button>
        <Button variant="primary" onPress={confirm}>
          {m.client_erase_confirm()}
        </Button>
      </div>
    </>
  );
}

interface EraseDialogProps {
  name: string;
  isPending: boolean;
  isDisabled: boolean;
  onConfirm: () => void;
}

/** "Eliminar cliente", then a dialog that asks first: it cannot be undone, and past totals change. */
function EraseDialog({ name, isPending, isDisabled, onConfirm }: EraseDialogProps): ReactElement {
  const content = useCallback(
    (close: () => void) => <ConfirmErase name={name} onConfirm={onConfirm} close={close} />,
    [name, onConfirm],
  );
  const trigger = useMemo(
    () => (
      <Button variant="ghost" isPending={isPending} isDisabled={isDisabled}>
        {m.client_erase()}
      </Button>
    ),
    [isDisabled, isPending],
  );
  return (
    <ModalDialog title={m.client_erase_title()} trigger={trigger} closeLabel={m.common_close()}>
      {content}
    </ModalDialog>
  );
}

/** What a client may ask of the studio (GDPR): a copy of their data, and to be forgotten. The owner's alone. */
function ClientPrivacy({ clientId, name }: { clientId: string; name: string }): ReactElement {
  const { download, isDownloading, erase, isErasing, failure } = useClientPrivacy(clientId, name);
  return (
    <section aria-labelledby="client-privacy" className="flex flex-col gap-4">
      <h2 id="client-privacy" className="text-xl font-semibold">
        {m.client_privacy_title()}
      </h2>
      <p className="max-w-(--container-prose) text-base text-muted-foreground">{m.client_privacy_body()}</p>
      <div className="flex flex-wrap gap-3">
        <Button variant="secondary" onPress={download} isPending={isDownloading} isDisabled={isErasing}>
          {m.client_export()}
        </Button>
        <EraseDialog name={name} isPending={isErasing} isDisabled={isDownloading} onConfirm={erase} />
      </div>
      {failure === undefined ? undefined : <ErrorNote>{failure}</ErrorNote>}
    </section>
  );
}

export { ClientPrivacy };
