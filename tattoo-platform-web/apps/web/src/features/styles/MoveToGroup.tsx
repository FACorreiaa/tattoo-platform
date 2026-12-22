import { useMutation } from "@tanstack/react-query";
import type { ReactElement } from "react";
import { useCallback, useMemo } from "react";

import { isStudioSwitch } from "@/lib/apiFailure.ts";
import { m } from "@/paraglide/messages.js";
import { ErrorNote } from "@/ui/ErrorNote.tsx";
import { Select } from "@/ui/Select.tsx";

import type { StyleGroup } from "./groupsQueries.ts";
import type { Style } from "./stylesQueries.ts";
import { stylesFailureMessage, updateStyle } from "./stylesQueries.ts";
import { useRefreshStyles } from "./useStyleWrites.ts";

interface MoveToGroupProps {
  studioSlug: string;
  style: Style;
  /** The post groups it can move to; never the one it is in. */
  targets: readonly StyleGroup[];
  /** Called once the API has moved it, before the lists are read again. */
  onMoved: (styleId: string) => void;
}

/**
 * "Mover para": choosing a group moves the value there at once, last. The empty option is the resting
 * one, so that the first group can be picked too. A value cannot go back to no group.
 */
function MoveToGroup({ studioSlug, style, targets, onMoved }: MoveToGroupProps): ReactElement {
  const refresh = useRefreshStyles(studioSlug);
  const move = useMutation({
    mutationFn: (groupId: string) => updateStyle(style.id, { groupId }),
    onSuccess: async () => {
      onMoved(style.id);
      await refresh();
    },
    // A refusal usually means this screen is behind: read the groups again.
    onError: refresh,
  });
  const { mutate } = move;
  const choose = useCallback(
    (groupId: string) => {
      if (groupId !== "") {
        mutate(groupId);
      }
    },
    [mutate],
  );
  const options = useMemo(
    () => [{ value: "", label: "" }, ...targets.map(({ id, name }) => ({ value: id, label: name }))],
    [targets],
  );
  // A line of its own: beside the buttons it would squeeze the value's name.
  return (
    <div className="flex w-full flex-col gap-2 sm:items-end">
      <Select
        label={m.styles_move_to()}
        value={move.isPending ? move.variables : ""}
        onChange={choose}
        options={options}
        isDisabled={move.isPending}
        className="flex-row items-center gap-3 *:data-[slot=label]:shrink-0 sm:w-64"
      />
      {move.isError && !isStudioSwitch(move.error) ? (
        <ErrorNote>{stylesFailureMessage(move.error)}</ErrorNote>
      ) : undefined}
    </div>
  );
}

export type { MoveToGroupProps };
export { MoveToGroup };
