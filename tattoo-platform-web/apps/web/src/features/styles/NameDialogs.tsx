import { useMutation } from "@tanstack/react-query";
import type { ReactElement, SubmitEvent } from "react";
import { useCallback, useState } from "react";

import { isStudioSwitch } from "@/lib/apiFailure.ts";
import { m } from "@/paraglide/messages.js";
import { Button } from "@/ui/Button.tsx";
import { ModalDialog } from "@/ui/Dialog.tsx";
import { ErrorNote } from "@/ui/ErrorNote.tsx";
import { TextField } from "@/ui/TextField.tsx";

import { stylesFailureMessage, validName } from "./stylesQueries.ts";
import { useRefreshStyles } from "./useStyleWrites.ts";

function fieldError(invalid: boolean, failure: Error | null): string | undefined {
  if (invalid) {
    return m.styles_error_name();
  }
  return failure === null || isStudioSwitch(failure) ? undefined : stylesFailureMessage(failure);
}

interface RenameProps {
  studioSlug: string;
  current: string;
  fieldLabel: string;
  save: (name: string) => Promise<unknown>;
}

function RenameForm({
  studioSlug,
  current,
  fieldLabel,
  save,
  close,
}: RenameProps & { close: () => void }): ReactElement {
  const [name, setName] = useState(current);
  const [invalid, setInvalid] = useState(false);
  const refresh = useRefreshStyles(studioSlug);
  const rename = useMutation({
    mutationFn: save,
    onSuccess: async () => {
      await refresh();
      close();
    },
  });
  const { mutate, reset } = rename;
  const change = useCallback(
    (value: string) => {
      setName(value);
      setInvalid(false);
      reset();
    },
    [reset],
  );
  const submit = useCallback(
    (event: SubmitEvent<HTMLFormElement>) => {
      event.preventDefault();
      const valid = validName(name);
      setInvalid(valid === undefined);
      if (valid === current) {
        close();
      } else if (valid !== undefined) {
        mutate(valid);
      }
    },
    [close, current, mutate, name],
  );
  return (
    <form noValidate onSubmit={submit} className="flex flex-col gap-4">
      <TextField
        label={fieldLabel}
        description={m.styles_name_hint()}
        value={name}
        onChange={change}
        error={fieldError(invalid, rename.error)}
      />
      <div className="flex flex-wrap justify-end gap-3">
        <Button variant="ghost" onPress={close}>
          {m.common_cancel()}
        </Button>
        <Button type="submit" variant="primary" isPending={rename.isPending}>
          {m.styles_save()}
        </Button>
      </div>
    </form>
  );
}

/** A button, then a dialog with the name to change. The same name closes it and sends nothing. */
function RenameDialog({
  title,
  trigger,
  studioSlug,
  current,
  fieldLabel,
  save,
}: RenameProps & { title: string; trigger: ReactElement }): ReactElement {
  const content = useCallback(
    (close: () => void) => (
      <RenameForm studioSlug={studioSlug} current={current} fieldLabel={fieldLabel} save={save} close={close} />
    ),
    [studioSlug, current, fieldLabel, save],
  );
  return (
    <ModalDialog title={title} trigger={trigger} closeLabel={m.common_close()}>
      {content}
    </ModalDialog>
  );
}

interface ArchiveProps {
  studioSlug: string;
  body: string;
  archive: () => Promise<unknown>;
}

function ConfirmArchive({ studioSlug, body, archive, close }: ArchiveProps & { close: () => void }): ReactElement {
  const refresh = useRefreshStyles(studioSlug);
  const write = useMutation({
    mutationFn: archive,
    onSuccess: async () => {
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

/** "Arquivar", then a dialog that says what archiving does and asks first. */
function ArchiveDialog({
  title,
  trigger,
  studioSlug,
  body,
  archive,
}: ArchiveProps & { title: string; trigger: ReactElement }): ReactElement {
  const content = useCallback(
    (close: () => void) => <ConfirmArchive studioSlug={studioSlug} body={body} archive={archive} close={close} />,
    [studioSlug, body, archive],
  );
  return (
    <ModalDialog title={title} trigger={trigger} closeLabel={m.common_close()}>
      {content}
    </ModalDialog>
  );
}

export { ArchiveDialog, RenameDialog };
