import { useMutation } from "@tanstack/react-query";
import type { ReactElement, SubmitEvent } from "react";
import { useCallback, useMemo, useState } from "react";

import { isStudioSwitch } from "@/lib/apiFailure.ts";
import { m } from "@/paraglide/messages.js";
import { Button } from "@/ui/Button.tsx";
import { ModalDialog } from "@/ui/Dialog.tsx";
import { ErrorNote } from "@/ui/ErrorNote.tsx";
import { TextField } from "@/ui/TextField.tsx";

import type { Style } from "./stylesQueries.ts";
import { archiveStyle, stylesFailureMessage, updateStyle, validName } from "./stylesQueries.ts";
import { useRefreshStyles } from "./useStyleWrites.ts";

interface DialogProps {
  studioSlug: string;
  style: Style;
}

function fieldError(invalid: boolean, failure: Error | null): string | undefined {
  if (invalid) {
    return m.styles_error_name();
  }
  return failure === null || isStudioSwitch(failure) ? undefined : stylesFailureMessage(failure);
}

function RenameForm({ studioSlug, style, close }: DialogProps & { close: () => void }): ReactElement {
  const [name, setName] = useState(style.name);
  const [invalid, setInvalid] = useState(false);
  const refresh = useRefreshStyles(studioSlug);
  const rename = useMutation({
    mutationFn: (next: string) => updateStyle(style.id, { name: next }),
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
      if (valid === style.name) {
        close();
      } else if (valid !== undefined) {
        mutate(valid);
      }
    },
    [close, mutate, name, style.name],
  );
  return (
    <form noValidate onSubmit={submit} className="flex flex-col gap-4">
      <TextField
        label={m.styles_rename_label()}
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

/** "Mudar o nome", then a dialog with the name to change. The same name closes it and sends nothing. */
function RenameStyle({ studioSlug, style }: DialogProps): ReactElement {
  const title = m.styles_rename({ name: style.name });
  const content = useCallback(
    (close: () => void) => <RenameForm studioSlug={studioSlug} style={style} close={close} />,
    [studioSlug, style],
  );
  const trigger = useMemo(() => <Button aria-label={title}>{m.styles_rename_short()}</Button>, [title]);
  return (
    <ModalDialog title={title} trigger={trigger} closeLabel={m.common_close()}>
      {content}
    </ModalDialog>
  );
}

function ConfirmArchive({ studioSlug, style, close }: DialogProps & { close: () => void }): ReactElement {
  const refresh = useRefreshStyles(studioSlug);
  const archive = useMutation({
    mutationFn: () => archiveStyle(style.id),
    onSuccess: async () => {
      await refresh();
      close();
    },
  });
  const { mutate } = archive;
  const confirm = useCallback(() => {
    mutate();
  }, [mutate]);
  return (
    <>
      <p className="text-base text-muted-foreground">{m.styles_archive_body()}</p>
      {archive.isError && !isStudioSwitch(archive.error) ? (
        <ErrorNote>{stylesFailureMessage(archive.error)}</ErrorNote>
      ) : undefined}
      <div className="flex flex-wrap justify-end gap-3">
        <Button variant="ghost" onPress={close}>
          {m.common_cancel()}
        </Button>
        <Button variant="primary" isPending={archive.isPending} onPress={confirm}>
          {m.styles_archive_confirm()}
        </Button>
      </div>
    </>
  );
}

/** "Arquivar", then a dialog that says what archiving does and asks first. */
function ArchiveStyle({ studioSlug, style }: DialogProps): ReactElement {
  const content = useCallback(
    (close: () => void) => <ConfirmArchive studioSlug={studioSlug} style={style} close={close} />,
    [studioSlug, style],
  );
  const label = m.styles_archive({ name: style.name });
  const trigger = useMemo(() => <Button aria-label={label}>{m.styles_archive_confirm()}</Button>, [label]);
  return (
    <ModalDialog title={m.styles_archive_title({ name: style.name })} trigger={trigger} closeLabel={m.common_close()}>
      {content}
    </ModalDialog>
  );
}

export { ArchiveStyle, RenameStyle };
