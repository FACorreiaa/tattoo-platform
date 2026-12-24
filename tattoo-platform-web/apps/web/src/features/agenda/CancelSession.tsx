import type { ReactElement } from "react";
import { useCallback, useMemo, useState } from "react";

import { m } from "@/paraglide/messages.js";
import { Button } from "@/ui/Button.tsx";
import { ModalDialog } from "@/ui/Dialog.tsx";

import type { Appointment } from "./agendaQueries.ts";
import { personOf } from "./agendaText.ts";
import { mailChoice, reachOf } from "./clientNews.ts";
import { NotifyClient } from "./NotifyClient.tsx";
import { useHasStarted } from "./useHasStarted.ts";

interface CancelSessionProps {
  session: Appointment;
  /** When it is, said back with whose it is before it goes. */
  when: string;
  isPending: boolean;
  /** Whether a mail goes to the client; undefined for one who gets none. */
  onConfirm: (notifyClient: boolean | undefined) => void;
}

function ConfirmCancel({
  session,
  when,
  onConfirm,
  close,
}: Omit<CancelSessionProps, "isPending"> & { close: () => void }): ReactElement {
  const [isTold, setIsTold] = useState(true);
  const reach = reachOf(session);
  const hasStarted = useHasStarted(session.startsAt);
  // Closed at once: the page's own button says that it is on its way, and the page what came of it.
  const confirm = useCallback(() => {
    close();
    onConfirm(mailChoice(reach, hasStarted, isTold).notifyClient);
  }, [close, hasStarted, isTold, onConfirm, reach]);
  return (
    <>
      <p className="text-base wrap-anywhere text-muted-foreground">
        {m.session_cancel_body({ name: personOf(session), when })}
      </p>
      <NotifyClient reach={hasStarted ? undefined : reach} isSelected={isTold} onChange={setIsTold} />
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
function CancelSession({ session, when, isPending, onConfirm }: CancelSessionProps): ReactElement {
  const content = useCallback(
    (close: () => void) => <ConfirmCancel session={session} when={when} onConfirm={onConfirm} close={close} />,
    [onConfirm, session, when],
  );
  const trigger = useMemo(() => <Button isPending={isPending}>{m.session_cancel()}</Button>, [isPending]);
  return (
    <ModalDialog title={m.session_cancel_title()} trigger={trigger} closeLabel={m.common_close()}>
      {content}
    </ModalDialog>
  );
}

export { CancelSession };
