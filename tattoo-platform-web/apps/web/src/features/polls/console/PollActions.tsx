import { useMutation, useQueryClient } from "@tanstack/react-query";
import type { ReactElement } from "react";
import { useCallback, useMemo } from "react";

import { isStudioSwitch } from "@/lib/apiFailure.ts";
import { m } from "@/paraglide/messages.js";
import { Button } from "@/ui/Button.tsx";
import { ModalDialog } from "@/ui/Dialog.tsx";
import { ErrorNote } from "@/ui/ErrorNote.tsx";

import type { Poll } from "./pollQueries.ts";
import { closePoll, openPoll, pollFailureMessage, pollsKey } from "./pollQueries.ts";

interface ConfirmCloseProps {
  isPending: boolean;
  close: () => void;
  /** Closes the poll, and calls `done` once it is closed. */
  onConfirm: (done: () => void) => void;
}

function ConfirmClose({ isPending, close, onConfirm }: ConfirmCloseProps): ReactElement {
  const confirm = useCallback(() => {
    onConfirm(close);
  }, [close, onConfirm]);
  return (
    <>
      <p className="text-base text-muted-foreground">{m.poll_close_body()}</p>
      <div className="flex flex-wrap justify-end gap-3">
        <Button onPress={close}>{m.common_cancel()}</Button>
        <Button variant="primary" isPending={isPending} onPress={confirm}>
          {m.poll_close_confirm()}
        </Button>
      </div>
    </>
  );
}

/** "Abrir sondagem" for a draft; "Fechar sondagem", after asking, for an open poll; a note for a closed one. */
function PollActions({ studioSlug, poll }: { studioSlug: string; poll: Poll }): ReactElement {
  const queryClient = useQueryClient();
  // The list holds every poll's state, and the results sit under the same key.
  const refresh = useCallback(
    () => queryClient.invalidateQueries({ queryKey: pollsKey(studioSlug) }),
    [queryClient, studioSlug],
  );
  const open = useMutation({ mutationFn: () => openPoll(poll.id), onSuccess: refresh });
  const close = useMutation({ mutationFn: () => closePoll(poll.id), onSuccess: refresh });
  const { mutate: sendOpen } = open;
  const { mutate: sendClose } = close;
  const pressOpen = useCallback(() => {
    sendOpen();
  }, [sendOpen]);
  const confirmClose = useCallback(
    (done: () => void) => {
      sendClose(undefined, { onSuccess: done });
    },
    [sendClose],
  );
  const dialog = useCallback(
    (shut: () => void) => <ConfirmClose isPending={close.isPending} close={shut} onConfirm={confirmClose} />,
    [close.isPending, confirmClose],
  );
  const trigger = useMemo(() => <Button className="self-start">{m.poll_close()}</Button>, []);
  if (poll.state === "closed") {
    return <p className="text-base text-muted-foreground">{m.poll_closed_note()}</p>;
  }
  const draft = poll.state === "draft";
  const failure = draft ? open.error : close.error;
  return (
    <div className="flex flex-col gap-3">
      {draft ? (
        <>
          <p className="max-w-(--container-prose) text-sm text-muted-foreground">{m.poll_open_hint()}</p>
          <Button className="self-start" isPending={open.isPending} onPress={pressOpen}>
            {m.poll_open()}
          </Button>
        </>
      ) : (
        <ModalDialog title={m.poll_close_title()} trigger={trigger} closeLabel={m.common_close()}>
          {dialog}
        </ModalDialog>
      )}
      {failure === null || isStudioSwitch(failure) ? undefined : (
        <ErrorNote>{pollFailureMessage(failure, draft ? m.poll_open_failed : m.poll_close_failed)}</ErrorNote>
      )}
    </div>
  );
}

export { PollActions };
