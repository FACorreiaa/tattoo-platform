import type { ReactElement } from "react";
import { useCallback, useMemo } from "react";

import { m } from "@/paraglide/messages.js";
import { Button } from "@/ui/Button.tsx";

import { ArchiveDialog, RenameDialog } from "./NameDialogs.tsx";
import type { Style } from "./stylesQueries.ts";
import { archiveStyle, updateStyle } from "./stylesQueries.ts";
import { renameButtonId } from "./useReorder.ts";

interface StyleDialogProps {
  studioSlug: string;
  style: Style;
}

function RenameStyle({ studioSlug, style }: StyleDialogProps): ReactElement {
  const title = m.styles_rename({ name: style.name });
  const save = useCallback((name: string) => updateStyle(style.id, { name }), [style.id]);
  const trigger = useMemo(
    () => (
      <Button id={renameButtonId(style.id)} aria-label={title}>
        {m.styles_rename_short()}
      </Button>
    ),
    [style.id, title],
  );
  return (
    <RenameDialog
      studioSlug={studioSlug}
      current={style.name}
      fieldLabel={m.styles_rename_label()}
      save={save}
      title={title}
      trigger={trigger}
    />
  );
}

function ArchiveStyle({ studioSlug, style }: StyleDialogProps): ReactElement {
  const archive = useCallback(() => archiveStyle(style.id), [style.id]);
  const label = m.styles_archive({ name: style.name });
  const trigger = useMemo(() => <Button aria-label={label}>{m.styles_archive_confirm()}</Button>, [label]);
  return (
    <ArchiveDialog
      studioSlug={studioSlug}
      body={m.styles_archive_body()}
      archive={archive}
      title={m.styles_archive_title({ name: style.name })}
      trigger={trigger}
    />
  );
}

export { ArchiveStyle, RenameStyle };
