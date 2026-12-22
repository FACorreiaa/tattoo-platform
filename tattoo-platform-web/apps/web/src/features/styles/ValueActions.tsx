import type { ReactElement } from "react";
import { useMemo } from "react";

import { m } from "@/paraglide/messages.js";

import type { Action } from "./ActionsMenu.tsx";
import { ActionsMenu } from "./ActionsMenu.tsx";
import { actionsButtonId } from "./focusAfter.ts";
import type { StyleGroup } from "./groupsQueries.ts";
import { MoveToGroup } from "./MoveToGroup.tsx";
import { ArchiveStyle, RenameStyle } from "./StyleDialogs.tsx";
import type { Style } from "./stylesQueries.ts";
import { useActionDialogs } from "./useActionDialogs.ts";

interface ValueActionsProps {
  studioSlug: string;
  style: Style;
  /** The post groups it can move to; with none there is no "Mover". */
  targets: readonly StyleGroup[];
}

/** A value's actions button, its menu and the dialogs the menu opens. */
function ValueActions({ studioSlug, style, targets }: ValueActionsProps): ReactElement {
  const { open, show, close, triggerRef } = useActionDialogs();
  const hasTargets = targets.length > 0;
  const actions = useMemo<Action[]>(
    () => [
      { kind: "rename", label: m.styles_rename_short() },
      ...(hasTargets ? [{ kind: "move" as const, label: m.styles_move_short() }] : []),
      { kind: "archive", label: m.styles_archive_confirm() },
    ],
    [hasTargets],
  );
  return (
    <>
      <ActionsMenu
        id={actionsButtonId(style.id)}
        label={m.styles_actions({ name: style.name })}
        actions={actions}
        onPick={show}
        triggerRef={triggerRef}
      />
      <RenameStyle
        studioSlug={studioSlug}
        style={style}
        isOpen={open === "rename"}
        onClose={close}
        returnFocusRef={triggerRef}
      />
      <MoveToGroup
        studioSlug={studioSlug}
        style={style}
        targets={targets}
        isOpen={open === "move"}
        onClose={close}
        returnFocusRef={triggerRef}
      />
      <ArchiveStyle
        studioSlug={studioSlug}
        style={style}
        isOpen={open === "archive"}
        onClose={close}
        returnFocusRef={triggerRef}
      />
    </>
  );
}

export { ValueActions };
