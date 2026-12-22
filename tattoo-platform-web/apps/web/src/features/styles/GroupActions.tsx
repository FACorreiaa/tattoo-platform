import type { ReactElement } from "react";
import { useMemo } from "react";

import { m } from "@/paraglide/messages.js";

import type { Action } from "./ActionsMenu.tsx";
import { ActionsMenu } from "./ActionsMenu.tsx";
import { ArchiveGroup, RenameGroup } from "./GroupDialogs.tsx";
import type { StyleGroup } from "./groupsQueries.ts";
import { useActionDialogs } from "./useActionDialogs.ts";

/** A group's actions button, its menu and dialogs. The photo group can only be renamed. */
function GroupActions({ studioSlug, group }: { studioSlug: string; group: StyleGroup }): ReactElement {
  const { open, show, close, triggerRef } = useActionDialogs();
  const isPhoto = group.target === "photo";
  const actions = useMemo<Action[]>(
    () => [
      { kind: "rename", label: m.styles_group_rename() },
      ...(isPhoto ? [] : [{ kind: "archive" as const, label: m.styles_group_archive() }]),
    ],
    [isPhoto],
  );
  return (
    <>
      <ActionsMenu
        id={`group-${group.id}-actions`}
        label={m.styles_actions({ name: group.name })}
        actions={actions}
        onPick={show}
        triggerRef={triggerRef}
      />
      <RenameGroup
        studioSlug={studioSlug}
        group={group}
        isOpen={open === "rename"}
        onClose={close}
        returnFocusRef={triggerRef}
      />
      {isPhoto ? undefined : (
        <ArchiveGroup
          studioSlug={studioSlug}
          group={group}
          isOpen={open === "archive"}
          onClose={close}
          returnFocusRef={triggerRef}
        />
      )}
    </>
  );
}

export { GroupActions };
