import { useMutation, useQueryClient } from "@tanstack/react-query";
import type { ReactElement } from "react";
import { useCallback, useMemo } from "react";

import { useRecheckWhenLost } from "@/features/campaigns/useRecheckWhenLost.ts";
import { isStudioSwitch } from "@/lib/apiFailure.ts";
import { m } from "@/paraglide/messages.js";
import { Button } from "@/ui/Button.tsx";
import { ModalDialog } from "@/ui/Dialog.tsx";
import { ErrorNote } from "@/ui/ErrorNote.tsx";

import { disconnectInstagram, instagramQuery } from "./instagramQueries.ts";

function ConfirmDisconnect({ onConfirm, close }: { onConfirm: () => void; close: () => void }): ReactElement {
  const confirm = useCallback(() => {
    close();
    onConfirm();
  }, [close, onConfirm]);
  return (
    <>
      <div className="flex flex-col gap-3 text-base text-muted-foreground">
        <p>{m.instagram_disconnect_posts()}</p>
        <p>{m.instagram_disconnect_access()}</p>
      </div>
      <div className="flex flex-wrap justify-end gap-3">
        <Button onPress={close}>{m.session_cancel_back()}</Button>
        <Button variant="primary" onPress={confirm}>
          {m.instagram_disconnect()}
        </Button>
      </div>
    </>
  );
}

/** "Desligar", then a dialog that says what stays at Instagram. */
function DisconnectInstagram({ studioSlug, onDone }: { studioSlug: string; onDone: () => void }): ReactElement {
  const queryClient = useQueryClient();
  const { mutate, isPending, error } = useMutation({
    mutationFn: disconnectInstagram,
    onSuccess: async () => {
      const { queryKey } = instagramQuery(studioSlug);
      // A read that began before would bring the connection back.
      await queryClient.cancelQueries({ queryKey });
      queryClient.setQueryData(queryKey, { status: "none" });
      onDone();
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
  const trigger = useMemo(() => <Button isPending={isPending}>{m.instagram_disconnect()}</Button>, [isPending]);
  return (
    <div className="flex flex-col items-start gap-4">
      {error === null || isStudioSwitch(error) ? undefined : <ErrorNote>{m.instagram_disconnect_failed()}</ErrorNote>}
      <ModalDialog title={m.instagram_disconnect_title()} trigger={trigger} closeLabel={m.common_close()}>
        {content}
      </ModalDialog>
    </div>
  );
}

export { DisconnectInstagram };
