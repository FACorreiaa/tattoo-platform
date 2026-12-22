import type { ReactElement, SubmitEvent } from "react";
import { useCallback, useMemo, useState } from "react";

import { isStudioSwitch } from "@/lib/apiFailure.ts";
import { m } from "@/paraglide/messages.js";
import { Button } from "@/ui/Button.tsx";
import { ErrorNote } from "@/ui/ErrorNote.tsx";
import { Select } from "@/ui/Select.tsx";

import type { StyleGroup } from "./groupsQueries.ts";
import type { Style } from "./stylesQueries.ts";
import { stylesFailureMessage } from "./stylesQueries.ts";
import { useMove } from "./useMove.ts";

interface MoveProps {
  studioSlug: string;
  style: Style;
  /** The post groups it can move to; never the one it is in. */
  targets: readonly StyleGroup[];
}

/** The group to move to, the first preselected, and a confirm: nothing is sent before it. */
function MoveForm({ studioSlug, style, targets, close }: MoveProps & { close: () => void }): ReactElement {
  const [chosen, setChosen] = useState<string>();
  // The choice, while it is still offered.
  const groupId = targets.find(({ id }) => id === chosen)?.id ?? targets[0]?.id;
  const move = useMove(studioSlug, style.id, close);
  const { mutate, reset } = move;
  const choose = useCallback(
    (target: string) => {
      setChosen(target);
      reset();
    },
    [reset],
  );
  const submit = useCallback(
    (event: SubmitEvent<HTMLFormElement>) => {
      event.preventDefault();
      if (groupId !== undefined) {
        mutate(groupId);
      }
    },
    [groupId, mutate],
  );
  const options = useMemo(() => targets.map(({ id, name }) => ({ value: id, label: name })), [targets]);
  return (
    <form noValidate onSubmit={submit} className="flex flex-col gap-4">
      <Select label={m.styles_move_to()} value={groupId ?? ""} onChange={choose} options={options} />
      {move.isError && !isStudioSwitch(move.error) ? (
        <ErrorNote>{stylesFailureMessage(move.error)}</ErrorNote>
      ) : undefined}
      <div className="flex flex-wrap justify-end gap-3">
        <Button variant="ghost" onPress={close}>
          {m.common_cancel()}
        </Button>
        <Button type="submit" variant="primary" isPending={move.isPending}>
          {m.styles_move_short()}
        </Button>
      </div>
    </form>
  );
}

export type { MoveProps };
export { MoveForm };
