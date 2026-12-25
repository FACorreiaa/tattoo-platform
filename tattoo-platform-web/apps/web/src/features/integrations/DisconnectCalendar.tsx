import { useMutation, useQueryClient } from "@tanstack/react-query";
import type { ReactElement } from "react";
import { useCallback, useMemo } from "react";

import { agendaKey } from "@/features/agenda/agendaQueries.ts";
import { useRecheckWhenLost } from "@/features/campaigns/useRecheckWhenLost.ts";
import { isStudioSwitch } from "@/lib/apiFailure.ts";
import { m } from "@/paraglide/messages.js";
import { Button } from "@/ui/Button.tsx";
import { ModalDialog } from "@/ui/Dialog.tsx";
import { ErrorNote } from "@/ui/ErrorNote.tsx";

import { calendarFailureMessage, disconnectCalendar, NOT_CONNECTED, useConnectionQuery } from "./calendarQueries.ts";

interface DisconnectCalendarProps {
  studioSlug: string;
  /** It is over; the button, and this, are about to go. */
  onDone: () => void;
}

function ConfirmDisconnect({ onConfirm, close }: { onConfirm: () => void; close: () => void }): ReactElement {
  // Closed at once: the card's own button says that it is on its way, and the card what came of it.
  const confirm = useCallback(() => {
    close();
    onConfirm();
  }, [close, onConfirm]);
  return (
    <>
      <div className="flex flex-col gap-3 text-base text-muted-foreground">
        <p>{m.calendar_disconnect_busy()}</p>
        <p>{m.calendar_disconnect_sessions()}</p>
        <p>{m.calendar_disconnect_again()}</p>
        <p>{m.calendar_disconnect_studios()}</p>
      </div>
      <div className="flex flex-wrap justify-end gap-3">
        <Button onPress={close}>{m.session_cancel_back()}</Button>
        <Button variant="primary" onPress={confirm}>
          {m.calendar_disconnect()}
        </Button>
      </div>
    </>
  );
}

/** "Desligar", then a dialog that says what it means: the busy times go with it. */
function DisconnectCalendar({ studioSlug, onDone }: DisconnectCalendarProps): ReactElement {
  const queryClient = useQueryClient();
  const { queryKey } = useConnectionQuery(studioSlug);
  const { mutate, isPending, error } = useMutation({
    mutationFn: disconnectCalendar,
    onSuccess: async () => {
      // A read that began before would bring the connection back.
      await queryClient.cancelQueries({ queryKey });
      queryClient.setQueryData(queryKey, NOT_CONNECTED);
      onDone();
      void queryClient.invalidateQueries({ queryKey: agendaKey(studioSlug) });
    },
  });
  useRecheckWhenLost(error);
  const disconnect = useCallback(() => {
    mutate();
  }, [mutate]);
  const content = useCallback(
    (close: () => void) => <ConfirmDisconnect onConfirm={disconnect} close={close} />,
    [disconnect],
  );
  const trigger = useMemo(() => <Button isPending={isPending}>{m.calendar_disconnect()}</Button>, [isPending]);
  return (
    <div className="flex flex-col items-start gap-4">
      {error === null || isStudioSwitch(error) ? undefined : (
        <ErrorNote>{calendarFailureMessage(error, () => m.calendar_disconnect_failed())}</ErrorNote>
      )}
      <ModalDialog title={m.calendar_disconnect_title()} trigger={trigger} closeLabel={m.common_close()}>
        {content}
      </ModalDialog>
    </div>
  );
}

export { DisconnectCalendar };
