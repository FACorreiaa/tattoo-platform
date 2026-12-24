import { ArrowDown, ArrowUp } from "lucide-react";
import type { ReactElement } from "react";
import { useCallback } from "react";

import { Button } from "@/ui/Button.tsx";

import type { Direction } from "./stylesQueries.ts";
import type { Kind, Reorder } from "./useReorder.ts";
import { moveButtonId } from "./useReorder.ts";

/** A square 44 px button for an arrow. */
const ARROW = "size-11 px-0";

interface ArrowsProps {
  kind: Kind;
  id: string;
  index: number;
  count: number;
  reorder: Reorder;
  upLabel: string;
  downLabel: string;
}

/** The up and down arrows of one value or group; 20 px icons in `currentColor`. */
function Arrows({ kind, id, index, count, reorder, upLabel, downLabel }: ArrowsProps): ReactElement {
  const { move, pending } = reorder;
  const up = useCallback(() => {
    move(index, "up");
  }, [index, move]);
  const down = useCallback(() => {
    move(index, "down");
  }, [index, move]);
  const moving: Direction | undefined = pending?.id === id ? pending.direction : undefined;
  return (
    <>
      <Button
        id={moveButtonId(kind, id, "up")}
        aria-label={upLabel}
        variant="quiet"
        className={ARROW}
        isDisabled={index === 0}
        isPending={moving === "up"}
        onPress={up}
      >
        <ArrowUp aria-hidden="true" className="size-5" />
      </Button>
      <Button
        id={moveButtonId(kind, id, "down")}
        aria-label={downLabel}
        variant="quiet"
        className={ARROW}
        isDisabled={index === count - 1}
        isPending={moving === "down"}
        onPress={down}
      >
        <ArrowDown aria-hidden="true" className="size-5" />
      </Button>
    </>
  );
}

export type { ArrowsProps };
export { Arrows };
