import type { ReactElement } from "react";
import { useCallback, useMemo } from "react";

import { m } from "@/paraglide/messages.js";

import { ArchiveDialog } from "./ArchiveDialog.tsx";
import type { FocusRequest } from "./focusAfter.ts";
import { PAGE_HEADING_ID } from "./focusAfter.ts";
import type { StyleGroup } from "./groupsQueries.ts";
import { archiveStyleGroup, updateStyleGroup } from "./groupsQueries.ts";
import type { DialogControl } from "./MenuDialog.tsx";
import { RenameDialog } from "./NameDialogs.tsx";

type GroupDialogProps = DialogControl & { studioSlug: string; group: StyleGroup };

function RenameGroup({ studioSlug, group, isOpen, onClose, returnFocusRef }: GroupDialogProps): ReactElement {
  const save = useCallback((name: string) => updateStyleGroup(group.id, { name }), [group.id]);
  return (
    <RenameDialog
      isOpen={isOpen}
      onClose={onClose}
      returnFocusRef={returnFocusRef}
      studioSlug={studioSlug}
      current={group.name}
      fieldLabel={m.styles_group_name_label()}
      save={save}
      title={m.styles_group_rename_named({ name: group.name })}
    />
  );
}

function ArchiveGroup({ studioSlug, group, isOpen, onClose, returnFocusRef }: GroupDialogProps): ReactElement {
  const { id } = group;
  const archive = useCallback(() => archiveStyleGroup(id), [id]);
  const after = useMemo<FocusRequest>(
    () => ({
      elementId: PAGE_HEADING_ID,
      isShown: ({ items }) => items.some((each) => each.id === id && each.archived),
    }),
    [id],
  );
  return (
    <ArchiveDialog
      isOpen={isOpen}
      onClose={onClose}
      returnFocusRef={returnFocusRef}
      studioSlug={studioSlug}
      body={m.styles_group_archive_body()}
      archive={archive}
      after={after}
      title={m.styles_group_archive_title({ name: group.name })}
    />
  );
}

export { ArchiveGroup, RenameGroup };
