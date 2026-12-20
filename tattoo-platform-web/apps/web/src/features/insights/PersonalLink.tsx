import { useMutation } from "@tanstack/react-query";
import type { ReactElement } from "react";
import { useCallback, useMemo } from "react";

import { isStudioSwitch } from "@/lib/apiFailure.ts";
import { useSingleFlight } from "@/lib/useSingleFlight.ts";
import { m } from "@/paraglide/messages.js";
import { Button } from "@/ui/Button.tsx";
import { ModalDialog } from "@/ui/Dialog.tsx";
import { ErrorNote } from "@/ui/ErrorNote.tsx";
import { TextField } from "@/ui/TextField.tsx";

import type { CopiedLink } from "./clientLink.ts";
import { copyPersonalLink, revokeClientLinks } from "./clientLink.ts";

const SECTION_TITLE = "text-xl font-semibold";

interface ConfirmRevokeProps {
  isPending: boolean;
  error: Error | null;
  /** Revokes, and calls `done` once the links are gone. */
  onConfirm: (done: () => void) => void;
  close: () => void;
}

function ConfirmRevoke({ isPending, error, onConfirm, close }: ConfirmRevokeProps): ReactElement {
  const confirm = useCallback(() => {
    onConfirm(close);
  }, [close, onConfirm]);
  return (
    <>
      <p className="text-base text-muted-foreground">{m.client_link_revoke_body()}</p>
      {error === null || isStudioSwitch(error) ? undefined : <ErrorNote>{m.client_link_revoke_failed()}</ErrorNote>}
      <div className="flex flex-wrap justify-end gap-3">
        <Button variant="ghost" onPress={close}>
          {m.common_cancel()}
        </Button>
        <Button variant="primary" isPending={isPending} onPress={confirm}>
          {m.client_link_revoke_confirm()}
        </Button>
      </div>
    </>
  );
}

/** What the last copy gave: the link in a field (to check, or to copy by hand) and whether it was copied. */
function Copied({ link }: { link: CopiedLink }): ReactElement {
  return (
    <div className="flex flex-col gap-2">
      <TextField label={m.client_link_field()} value={link.url} isReadOnly />
      <output className="text-sm text-muted-foreground">
        {link.copied ? m.client_link_copied() : m.client_link_manual()}
      </output>
    </div>
  );
}

/**
 * A client's personal link: "Copiar link pessoal" mints a new one on every press and copies it (the
 * earlier ones keep working), and "Revogar" ends them all after a dialog asks. Staff only: the API
 * refuses a guest, so never render it for one.
 */
function PersonalLink({ clientId }: { clientId: string }): ReactElement {
  const copy = useMutation({ mutationFn: (pending: Promise<CopiedLink>) => pending, retry: false });
  const revoke = useMutation({ mutationFn: () => revokeClientLinks(clientId), retry: false });
  const flight = useSingleFlight();
  const { mutate: settleCopy, reset: resetCopy } = copy;
  const { mutate: sendRevoke, reset: resetRevoke } = revoke;
  const pressCopy = useCallback(() => {
    if (!flight.begin()) {
      return;
    }
    resetRevoke();
    // Started here, inside the press, so the clipboard write is the user's own gesture.
    settleCopy(copyPersonalLink(clientId), { onSettled: flight.end });
  }, [clientId, flight, resetRevoke, settleCopy]);
  const confirmRevoke = useCallback(
    (done: () => void) => {
      sendRevoke(undefined, {
        onSuccess: () => {
          // The link on the page is one of those that just stopped working.
          resetCopy();
          done();
        },
      });
    },
    [resetCopy, sendRevoke],
  );
  const dialog = useCallback(
    (close: () => void) => (
      <ConfirmRevoke isPending={revoke.isPending} error={revoke.error} close={close} onConfirm={confirmRevoke} />
    ),
    [confirmRevoke, revoke.error, revoke.isPending],
  );
  // A dialog opened again starts clean; closing it keeps "Links revogados" on the page.
  const onOpenChange = useCallback(
    (isOpen: boolean) => {
      if (isOpen) {
        resetRevoke();
      }
    },
    [resetRevoke],
  );
  const trigger = useMemo(() => <Button>{m.client_link_revoke()}</Button>, []);
  return (
    <section aria-labelledby="client-link" className="flex max-w-(--container-prose) flex-col gap-4">
      <h2 id="client-link" className={SECTION_TITLE}>
        {m.client_link_title()}
      </h2>
      <p className="text-base text-muted-foreground">{m.client_link_lead()}</p>
      <div className="flex flex-wrap gap-3">
        <Button isPending={copy.isPending} onPress={pressCopy}>
          {m.client_link_copy()}
        </Button>
        <ModalDialog
          title={m.client_link_revoke_title()}
          trigger={trigger}
          closeLabel={m.common_close()}
          onOpenChange={onOpenChange}
        >
          {dialog}
        </ModalDialog>
      </div>
      {copy.isSuccess ? <Copied link={copy.data} /> : undefined}
      {copy.isError && !isStudioSwitch(copy.error) ? <ErrorNote>{m.client_link_failed()}</ErrorNote> : undefined}
      {revoke.isSuccess ? (
        <output className="text-sm text-muted-foreground">{m.client_link_revoked()}</output>
      ) : undefined}
    </section>
  );
}

export { PersonalLink };
