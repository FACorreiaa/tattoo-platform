import type { ReactElement } from "react";
import { useCallback, useMemo } from "react";

import { m } from "@/paraglide/messages.js";

import { ArchiveDialog } from "./ArchiveDialog.tsx";
import type { FocusRequest } from "./focusAfter.ts";
import { groupHeadingId, UNGROUPED_HEADING_ID, valueIn } from "./focusAfter.ts";
import type { DialogControl } from "./MenuDialog.tsx";
import { RenameDialog } from "./NameDialogs.tsx";
import type { Style } from "./stylesQueries.ts";
import { archiveStyle, updateStyle } from "./stylesQueries.ts";

type StyleDialogProps = DialogControl & { studioSlug: string; style: Style };

function RenameStyle({ studioSlug, style, isOpen, onClose, returnFocusRef }: StyleDialogProps): ReactElement {
  const save = useCallback((name: string) => updateStyle(style.id, { name }), [style.id]);
  return (
    <RenameDialog
      isOpen={isOpen}
      onClose={onClose}
      returnFocusRef={returnFocusRef}
      studioSlug={studioSlug}
      current={style.name}
      fieldLabel={m.styles_rename_label()}
      save={save}
      title={m.styles_rename({ name: style.name })}
    />
  );
}

function ArchiveStyle({ studioSlug, style, isOpen, onClose, returnFocusRef }: StyleDialogProps): ReactElement {
  const { id, groupId } = style;
  const archive = useCallback(() => archiveStyle(id), [id]);
  // Focus goes to the heading of the section the value leaves.
  const after = useMemo<FocusRequest>(
    () => ({
      elementId: groupId === undefined ? UNGROUPED_HEADING_ID : groupHeadingId(groupId),
      isShown: (catalogue) => valueIn(catalogue, id)?.archived !== false,
    }),
    [groupId, id],
  );
  return (
    <ArchiveDialog
      isOpen={isOpen}
      onClose={onClose}
      returnFocusRef={returnFocusRef}
      studioSlug={studioSlug}
      body={m.styles_archive_body()}
      archive={archive}
      after={after}
      title={m.styles_archive_title({ name: style.name })}
    />
  );
}

export { ArchiveStyle, RenameStyle };
