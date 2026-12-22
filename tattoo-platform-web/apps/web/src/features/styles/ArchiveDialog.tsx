import { useMutation } from "@tanstack/react-query";
import type { ReactElement } from "react";
import { useCallback, useContext } from "react";

import { isStudioSwitch } from "@/lib/apiFailure.ts";
import { m } from "@/paraglide/messages.js";
import { Button } from "@/ui/Button.tsx";
import { ErrorNote } from "@/ui/ErrorNote.tsx";

import type { FocusRequest } from "./focusAfter.ts";
import { FocusAfter } from "./focusAfter.ts";
import type { DialogControl } from "./MenuDialog.tsx";
import { MenuDialog } from "./MenuDialog.tsx";
import { stylesFailureMessage } from "./stylesQueries.ts";
import { useRefreshStyles } from "./useStyleWrites.ts";

interface ArchiveProps {
  studioSlug: string;
  body: string;
  archive: () => Promise<unknown>;
  /** Where focus goes once it is archived and gone from its list. */
  after: FocusRequest;
}

function ConfirmArchive({
  studioSlug,
  body,
  archive,
  after,
  close,
}: ArchiveProps & { close: () => void }): ReactElement {
  const refresh = useRefreshStyles(studioSlug);
  const focusAfter = useContext(FocusAfter);
  const write = useMutation({
    mutationFn: archive,
    onSuccess: async () => {
      focusAfter(after);
      await refresh();
      close();
    },
  });
  const { mutate } = write;
  const confirm = useCallback(() => {
    mutate();
  }, [mutate]);
  return (
    <>
      <p className="text-base text-muted-foreground">{body}</p>
      {write.isError && !isStudioSwitch(write.error) ? (
        <ErrorNote>{stylesFailureMessage(write.error)}</ErrorNote>
      ) : undefined}
      <div className="flex flex-wrap justify-end gap-3">
        <Button variant="ghost" onPress={close}>
          {m.common_cancel()}
        </Button>
        <Button variant="primary" isPending={write.isPending} onPress={confirm}>
          {m.styles_archive_confirm()}
        </Button>
      </div>
    </>
  );
}

/** A dialog that says what archiving does and asks first. */
function ArchiveDialog({
  title,
  isOpen,
  onClose,
  returnFocusRef,
  studioSlug,
  body,
  archive,
  after,
}: ArchiveProps & DialogControl & { title: string }): ReactElement {
  const content = useCallback(
    (close: () => void) => (
      <ConfirmArchive studioSlug={studioSlug} body={body} archive={archive} after={after} close={close} />
    ),
    [studioSlug, body, archive, after],
  );
  return (
    <MenuDialog title={title} isOpen={isOpen} onClose={onClose} returnFocusRef={returnFocusRef}>
      {content}
    </MenuDialog>
  );
}

export { ArchiveDialog };
