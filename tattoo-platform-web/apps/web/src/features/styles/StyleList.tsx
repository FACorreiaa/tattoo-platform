import type { ReactElement } from "react";
import { useCallback } from "react";

import { isStudioSwitch } from "@/lib/apiFailure.ts";
import { m } from "@/paraglide/messages.js";
import { Button } from "@/ui/Button.tsx";
import { ErrorNote } from "@/ui/ErrorNote.tsx";

import { ArchiveStyle, RenameStyle } from "./StyleDialogs.tsx";
import type { Direction, Style } from "./stylesQueries.ts";
import { stylesFailureMessage } from "./stylesQueries.ts";
import type { Reorder } from "./useReorder.ts";
import { moveButtonId, useReorder } from "./useReorder.ts";

const ROW = "flex min-h-11 flex-wrap items-center gap-x-4 gap-y-2 border-b border-border py-2";
const NAME = "min-w-0 flex-1 text-base break-words";
/** A square 44 px button for an arrow. */
const ARROW = "size-11 px-0";

/** 20 px, 1.5 px stroke, `currentColor`: an arrow up, or the same turned down. */
function Arrow({ direction }: { direction: Direction }): ReactElement {
  return (
    <svg
      aria-hidden="true"
      className={direction === "up" ? "size-5" : "size-5 rotate-180"}
      fill="none"
      stroke="currentColor"
      strokeLinecap="round"
      strokeLinejoin="round"
      strokeWidth="1.5"
      viewBox="0 0 20 20"
    >
      <path d="M10 15.25V4.75m-4.25 4L10 4.75l4.25 4" />
    </svg>
  );
}

interface RowProps {
  studioSlug: string;
  style: Style;
  index: number;
  count: number;
  reorder: Reorder;
}

/** One active style, for the owner: its name, the two arrows, "Mudar o nome" and "Arquivar". */
function OwnerRow({ studioSlug, style, index, count, reorder }: RowProps): ReactElement {
  const { move, pending } = reorder;
  const up = useCallback(() => {
    move(index, "up");
  }, [index, move]);
  const down = useCallback(() => {
    move(index, "down");
  }, [index, move]);
  const moving = pending?.styleId === style.id ? pending.direction : undefined;
  return (
    <li className={ROW}>
      <span data-testid="style-name" className={NAME}>
        {style.name}
      </span>
      <div className="flex flex-wrap gap-2">
        <Button
          id={moveButtonId(style.id, "up")}
          aria-label={m.styles_move_up({ name: style.name })}
          className={ARROW}
          isDisabled={index === 0}
          isPending={moving === "up"}
          onPress={up}
        >
          <Arrow direction="up" />
        </Button>
        <Button
          id={moveButtonId(style.id, "down")}
          aria-label={m.styles_move_down({ name: style.name })}
          className={ARROW}
          isDisabled={index === count - 1}
          isPending={moving === "down"}
          onPress={down}
        >
          <Arrow direction="down" />
        </Button>
        <RenameStyle studioSlug={studioSlug} style={style} />
        <ArchiveStyle studioSlug={studioSlug} style={style} />
      </div>
    </li>
  );
}

interface ActiveStylesProps {
  studioSlug: string;
  active: readonly Style[];
  archived: readonly Style[];
  /** The owner changes the styles; everyone else on the staff reads them. */
  canEdit: boolean;
}

/** The active styles in order. For the owner each row has its controls; a move is said to a screen reader. */
function ActiveStyles({ studioSlug, active, archived, canEdit }: ActiveStylesProps): ReactElement {
  const reorder = useReorder(studioSlug, active, archived);
  if (active.length === 0) {
    return <p className="text-base text-muted-foreground">{m.styles_empty()}</p>;
  }
  return (
    <div className="flex max-w-(--container-prose) flex-col gap-3">
      <ul aria-label={m.styles_list_label()} className="flex flex-col border-t border-border">
        {active.map((style, index) =>
          canEdit ? (
            <OwnerRow
              key={style.id}
              studioSlug={studioSlug}
              style={style}
              index={index}
              count={active.length}
              reorder={reorder}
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
      <output className="sr-only">{reorder.said}</output>
      {reorder.error === null || isStudioSwitch(reorder.error) ? undefined : (
        <ErrorNote>{stylesFailureMessage(reorder.error)}</ErrorNote>
      )}
    </div>
  );
}

export type { ActiveStylesProps };
export { ActiveStyles };
