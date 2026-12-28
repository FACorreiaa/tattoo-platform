import { useMutation, useQueryClient } from "@tanstack/react-query";
import type { ReactElement } from "react";
import { useCallback, useMemo, useState } from "react";

import { isSessionLost, isStudioSwitch } from "@/lib/apiFailure.ts";
import { m } from "@/paraglide/messages.js";
import { Button } from "@/ui/Button.tsx";
import { ModalDialog } from "@/ui/Dialog.tsx";
import { ErrorNote } from "@/ui/ErrorNote.tsx";

import type { GuestSpot } from "./guestQueries.ts";
import { cancelSpot, guestFailureMessage, spotsKey } from "./guestQueries.ts";

interface ConfirmCancelProps {
  isPending: boolean;
  error: Error | null;
  close: () => void;
  onConfirm: () => void;
}

function ConfirmCancel({ isPending, error, close, onConfirm }: ConfirmCancelProps): ReactElement {
  return (
    <>
      <p className="text-base text-muted-foreground">{m.guest_cancel_body()}</p>
      {error === null || isStudioSwitch(error) ? undefined : (
        <ErrorNote>{guestFailureMessage(error, () => m.guest_cancel_failed())}</ErrorNote>
      )}
      <div className="flex flex-wrap justify-end gap-3">
        <Button onPress={close}>{m.guest_cancel_keep()}</Button>
        <Button variant="primary" isPending={isPending} onPress={onConfirm}>
          {m.guest_cancel_confirm()}
        </Button>
      </div>
    </>
  );
}

interface CancelSpotProps {
  spot: GuestSpot;
  studioSlug: string;
  /** Called with the spot's id once it is cancelled, before the list reloads. */
  onCancelled: (spotId: string) => void;
  onSessionLost: (() => void) | undefined;
}

/**
 * "Cancelar", then a dialog that asks first: it cannot be undone. A failure is said in the dialog. Once
 * cancelled, the row leaves for the past group and takes this button with it, so `GuestSpots` moves focus.
 */
function CancelSpot({ spot, studioSlug, onCancelled, onSessionLost }: CancelSpotProps): ReactElement {
  const queryClient = useQueryClient();
  const [isOpen, setIsOpen] = useState(false);
  const { mutate, reset, isPending, error } = useMutation({
    mutationFn: () => cancelSpot(spot.id),
    // Still pending in both of these, so they close the dialog themselves, past the guard in `change`.
    onSuccess: async () => {
      onCancelled(spot.id);
      await queryClient.invalidateQueries({ queryKey: spotsKey(studioSlug) });
      setIsOpen(false);
    },
    onError: (failure) => {
      // The console says these two, on the page the dialog would cover.
      if (isSessionLost(failure) || isStudioSwitch(failure)) {
        setIsOpen(false);
      }
      if (isSessionLost(failure)) {
        onSessionLost?.();
      }
    },
  });
  const confirm = useCallback(() => {
    mutate();
  }, [mutate]);
  const change = useCallback(
    (next: boolean) => {
      // A request on its way cannot be taken back: the dialog stays until it is answered.
      if (isPending) {
        return;
      }
      // A dialog opened again starts clean.
      if (next) {
        reset();
      }
      setIsOpen(next);
    },
    [isPending, reset],
  );
  const dialog = useCallback(
    (close: () => void) => <ConfirmCancel isPending={isPending} error={error} close={close} onConfirm={confirm} />,
    [isPending, error, confirm],
  );
  const label = m.guest_cancel_named({ name: spot.guestName });
  const trigger = useMemo(() => <Button aria-label={label}>{m.common_cancel()}</Button>, [label]);
  return (
    <ModalDialog
      title={m.guest_cancel_title({ name: spot.guestName })}
      trigger={trigger}
      closeLabel={m.common_close()}
      isOpen={isOpen}
      onOpenChange={change}
    >
      {dialog}
    </ModalDialog>
  );
}

export type { CancelSpotProps };
export { CancelSpot };
