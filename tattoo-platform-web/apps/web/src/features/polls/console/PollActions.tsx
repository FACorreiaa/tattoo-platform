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
  error: Error | null;
  close: () => void;
  /** Closes the poll, and calls `done` once it is closed. */
  onConfirm: (done: () => void) => void;
}

function ConfirmClose({ isPending, error, close, onConfirm }: ConfirmCloseProps): ReactElement {
  const confirm = useCallback(() => {
    onConfirm(close);
  }, [close, onConfirm]);
  return (
    <>
      <p className="text-base text-muted-foreground">{m.poll_close_body()}</p>
      {error === null || isStudioSwitch(error) ? undefined : (
        <ErrorNote>{pollFailureMessage(error, m.poll_close_failed)}</ErrorNote>
      )}
      <div className="flex flex-wrap justify-end gap-3">
        <Button onPress={close}>{m.common_cancel()}</Button>
        <Button variant="primary" isPending={isPending} onPress={confirm}>
          {m.poll_close_confirm()}
        </Button>
      </div>
    </>
  );
}

/** "Fechar sondagem": asks first, and says in the dialog when closing failed, where the visitor is looking. */
function ClosePoll({ pollId, refresh }: { pollId: string; refresh: () => Promise<void> }): ReactElement {
  const { mutate, reset, isPending, error } = useMutation({ mutationFn: () => closePoll(pollId), onSuccess: refresh });
  const confirmClose = useCallback(
    (done: () => void) => {
      mutate(undefined, { onSuccess: done });
    },
    [mutate],
  );
  const dialog = useCallback(
    (shut: () => void) => <ConfirmClose isPending={isPending} error={error} close={shut} onConfirm={confirmClose} />,
    [isPending, error, confirmClose],
  );
  // A dialog opened again starts clean.
  const onOpenChange = useCallback(
    (isOpen: boolean) => {
      if (isOpen) {
        reset();
      }
    },
    [reset],
  );
  const trigger = useMemo(() => <Button className="self-start">{m.poll_close()}</Button>, []);
  return (
    <ModalDialog
      title={m.poll_close_title()}
      trigger={trigger}
      closeLabel={m.common_close()}
      onOpenChange={onOpenChange}
    >
      {dialog}
    </ModalDialog>
  );
}

interface PollActionsProps {
  studioSlug: string;
  poll: Poll;
  /** The draft has changes that are not saved: it can be opened once they are. */
  isUnsaved: boolean;
}

/** "Abrir sondagem" for a draft; "Fechar sondagem", after asking, for an open poll; a note for a closed one. */
function PollActions({ studioSlug, poll, isUnsaved }: PollActionsProps): ReactElement {
  const queryClient = useQueryClient();
  // The list holds every poll's state, and the results sit under the same key.
  const refresh = useCallback(
    () => queryClient.invalidateQueries({ queryKey: pollsKey(studioSlug) }),
    [queryClient, studioSlug],
  );
  const open = useMutation({ mutationFn: () => openPoll(poll.id), onSuccess: refresh });
  const { mutate: sendOpen } = open;
  const pressOpen = useCallback(() => {
    sendOpen();
  }, [sendOpen]);
  if (poll.state === "closed") {
    return <p className="text-base text-muted-foreground">{m.poll_closed_note()}</p>;
  }
  if (poll.state !== "draft") {
    return <ClosePoll pollId={poll.id} refresh={refresh} />;
  }
  return (
    <div className="flex flex-col gap-3">
      <p className="max-w-(--container-prose) text-sm text-muted-foreground">
        {isUnsaved ? m.poll_open_unsaved() : m.poll_open_hint()}
      </p>
      <Button className="self-start" isPending={open.isPending} isDisabled={isUnsaved} onPress={pressOpen}>
        {m.poll_open()}
      </Button>
      {open.error === null || isStudioSwitch(open.error) ? undefined : (
        <ErrorNote>{pollFailureMessage(open.error, m.poll_open_failed)}</ErrorNote>
      )}
    </div>
  );
}

export { PollActions };
