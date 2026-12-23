import { useMutation } from "@tanstack/react-query";
import type { ReactElement } from "react";
import { useCallback, useMemo } from "react";

import { useRecheckWhenLost } from "@/features/campaigns/useRecheckWhenLost.ts";
import { isStudioSwitch } from "@/lib/apiFailure.ts";
import { m } from "@/paraglide/messages.js";
import { Button } from "@/ui/Button.tsx";
import { ModalDialog } from "@/ui/Dialog.tsx";
import { ErrorNote } from "@/ui/ErrorNote.tsx";

import { agendaFailureMessage } from "./agendaQueries.ts";
import type { Service } from "./serviceQueries.ts";
import { archiveService } from "./serviceQueries.ts";

interface ArchiveServiceProps {
  service: Service;
  onArchived: (service: Service) => void;
}

function ConfirmArchive({ service, onArchived, close }: ArchiveServiceProps & { close: () => void }): ReactElement {
  const { id } = service;
  const { mutate, isPending, error } = useMutation({ mutationFn: archiveService, onSuccess: onArchived });
  useRecheckWhenLost(error);
  const confirm = useCallback(() => {
    mutate(id);
  }, [id, mutate]);
  return (
    <>
      <p className="text-base text-muted-foreground">{m.services_archive_body()}</p>
      {error === null || isStudioSwitch(error) ? undefined : (
        <ErrorNote>{agendaFailureMessage(error, () => m.services_archive_failed())}</ErrorNote>
      )}
      <div className="flex flex-wrap justify-end gap-3">
        <Button onPress={close}>{m.common_cancel()}</Button>
        <Button variant="primary" isPending={isPending} onPress={confirm}>
          {m.services_archive()}
        </Button>
      </div>
    </>
  );
}

/** "Arquivar", which says what it does and asks first: there is no way back. */
function ArchiveService({ service, onArchived }: ArchiveServiceProps): ReactElement {
  const content = useCallback(
    (close: () => void) => <ConfirmArchive service={service} onArchived={onArchived} close={close} />,
    [onArchived, service],
  );
  const trigger = useMemo(() => <Button>{m.services_archive()}</Button>, []);
  return (
    <ModalDialog
      title={m.services_archive_title({ name: service.name })}
      trigger={trigger}
      closeLabel={m.common_close()}
    >
      {content}
    </ModalDialog>
  );
}

export { ArchiveService };
