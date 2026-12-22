import type { ReactElement } from "react";
import { useCallback, useMemo } from "react";

import { m } from "@/paraglide/messages.js";
import { Button } from "@/ui/Button.tsx";

import type { StyleGroup } from "./groupsQueries.ts";
import { archiveStyleGroup, updateStyleGroup } from "./groupsQueries.ts";
import { ArchiveDialog, RenameDialog } from "./NameDialogs.tsx";

interface GroupDialogProps {
  studioSlug: string;
  group: StyleGroup;
}

function RenameGroup({ studioSlug, group }: GroupDialogProps): ReactElement {
  const save = useCallback((name: string) => updateStyleGroup(group.id, { name }), [group.id]);
  const label = m.styles_group_rename();
  const trigger = useMemo(() => <Button>{label}</Button>, [label]);
  return (
    <RenameDialog
      studioSlug={studioSlug}
      current={group.name}
      fieldLabel={m.styles_group_name_label()}
      save={save}
      title={label}
      trigger={trigger}
    />
  );
}

function ArchiveGroup({ studioSlug, group }: GroupDialogProps): ReactElement {
  const archive = useCallback(() => archiveStyleGroup(group.id), [group.id]);
  const label = m.styles_group_archive();
  const trigger = useMemo(() => <Button>{label}</Button>, [label]);
  return (
    <ArchiveDialog
      studioSlug={studioSlug}
      body={m.styles_group_archive_body()}
      archive={archive}
      title={label}
      trigger={trigger}
    />
  );
}

export { ArchiveGroup, RenameGroup };
