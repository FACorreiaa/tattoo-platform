import type { ReactElement } from "react";

import { m } from "@/paraglide/messages.js";

import { Arrows } from "./Arrows.tsx";
import type { StyleGroup } from "./groupsQueries.ts";
import { MoveToGroup } from "./MoveToGroup.tsx";
import { ReorderStatus } from "./ReorderStatus.tsx";
import { ArchiveStyle, RenameStyle } from "./StyleDialogs.tsx";
import type { Style } from "./stylesQueries.ts";
import type { Reorder } from "./useReorder.ts";
import { useValueOrder } from "./useValueOrder.ts";

const ROW = "flex min-h-11 flex-wrap items-center gap-x-4 gap-y-2 border-b border-border py-2";
const NAME = "min-w-0 flex-1 text-base break-words";

interface RowProps {
  studioSlug: string;
  style: Style;
  index: number;
  count: number;
  reorder: Reorder;
  targets: readonly StyleGroup[];
  onMoved: (styleId: string) => void;
}

/** One value, for the owner: its name, the arrows, "Mudar o nome", "Arquivar" and "Mover para". */
function OwnerRow({ studioSlug, style, index, count, reorder, targets, onMoved }: RowProps): ReactElement {
  return (
    <li className={ROW}>
      <span data-testid="style-name" className={NAME}>
        {style.name}
      </span>
      <div className="flex flex-wrap gap-2">
        <Arrows
          kind="style"
          id={style.id}
          index={index}
          count={count}
          reorder={reorder}
          upLabel={m.styles_move_up({ name: style.name })}
          downLabel={m.styles_move_down({ name: style.name })}
        />
        <RenameStyle studioSlug={studioSlug} style={style} />
        <ArchiveStyle studioSlug={studioSlug} style={style} />
      </div>
      {targets.length === 0 ? undefined : (
        <MoveToGroup studioSlug={studioSlug} style={style} targets={targets} onMoved={onMoved} />
      )}
    </li>
  );
}

interface ActiveStylesProps {
  studioSlug: string;
  /** The id of the group; undefined for the values that belong to none. */
  groupId: string | undefined;
  /** Every value of the list, archived ones included, as the query gives them. */
  values: readonly Style[];
  /** The id of the heading that names the list. */
  labelledBy: string;
  /** Where its values can move to; none for the photo group. */
  targets: readonly StyleGroup[];
  /** The owner changes the values; everyone else on the staff reads them. */
  canEdit: boolean;
  onMoved: (styleId: string) => void;
}

/** A group's active values in order. For the owner each row has its controls; a move is said to a screen reader. */
function ActiveStyles({
  studioSlug,
  groupId,
  values,
  labelledBy,
  targets,
  canEdit,
  onMoved,
}: ActiveStylesProps): ReactElement | undefined {
  const { active, reorder } = useValueOrder(studioSlug, groupId, values);
  if (active.length === 0) {
    return undefined;
  }
  return (
    <div className="flex flex-col gap-3">
      <ul aria-labelledby={labelledBy} className="flex flex-col border-t border-border">
        {active.map((style, index) =>
          canEdit ? (
            <OwnerRow
              key={style.id}
              studioSlug={studioSlug}
              style={style}
              index={index}
              count={active.length}
              reorder={reorder}
              targets={targets}
              onMoved={onMoved}
            />
          ) : (
            <li key={style.id} className={ROW}>
              <span data-testid="style-name" className={NAME}>
                {style.name}
              </span>
            </li>
          ),
        )}
      </ul>
      <ReorderStatus reorder={reorder} />
    </div>
  );
}

export type { ActiveStylesProps };
export { ActiveStyles };
