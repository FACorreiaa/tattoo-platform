import { useMutation } from "@tanstack/react-query";
import { useCallback, useEffect, useRef, useState } from "react";

import { formatNumber } from "@/features/vip/vipFormat.ts";
import { useSingleFlight } from "@/lib/useSingleFlight.ts";
import { m } from "@/paraglide/messages.js";

import type { Direction, Positioned } from "./stylesQueries.ts";
import { moved, outOfPlace } from "./stylesQueries.ts";
import { useRefreshStyles } from "./useStyleWrites.ts";

/** What is being ordered: the values of one list, or the groups. */
type Kind = "style" | "group";

/** The id of an arrow button, so focus can be put back on it after the list is redrawn. */
function moveButtonId(kind: Kind, id: string, direction: Direction): string {
  return `${kind}-${id}-${direction}`;
}

interface Move {
  id: string;
  direction: Direction;
}

interface Reorder {
  move: (index: number, direction: Direction) => void;
  /** The move on its way, for its button's spinner. */
  pending: Move | undefined;
  error: Error | null;
  /** What could not be moved, while `error` says why. */
  failedId: string | undefined;
  /** What the last move did, for the screen reader: "… está agora na posição 2 de 3." */
  said: string | undefined;
}

interface ReorderOptions<Item> {
  studioSlug: string;
  kind: Kind;
  /** The list in order, as drawn. Keep it stable between renders: a new one is taken as a redraw. */
  active: readonly Item[];
  /** Rewrites the cached list, so the new order shows at once. */
  show: (next: Item[]) => void;
  /** Tells the API one item's new position. */
  save: (item: Item) => Promise<unknown>;
}

/**
 * Moving a value or a group one place. The new order shows at once, then the API is told each changed
 * position and the list is read again, which also undoes the order when a write failed (the writes are
 * not one transaction), once every write has been answered. One move at a time in a list. Focus stays with what moved: on the arrow that
 * was pressed, or on the other one when it reached an end and that arrow went disabled.
 */
function useReorder<Item extends Positioned & { name: string }>({
  studioSlug,
  kind,
  active,
  show,
  save,
}: ReorderOptions<Item>): Reorder {
  const refresh = useRefreshStyles(studioSlug);
  const flight = useSingleFlight();
  // The move whose new order has not been drawn yet: what moved takes focus once it is.
  const toFocus = useRef<Move>(undefined);
  const [said, setSaid] = useState<string>();
  const write = useMutation({
    mutationFn: async ({ changed }: Move & { changed: Item[] }) => {
      // Every answer is waited for: reading the list while a write is on its way could keep a stale order.
      const answers = await Promise.allSettled(changed.map((item) => save(item)));
      const failed = answers.find((answer) => answer.status === "rejected");
      if (failed !== undefined) {
        throw failed.reason;
      }
    },
    retry: false,
    onError: (_failure, { id, direction }) => {
      // The list is about to be read again and drawn in its old order: keep focus with what moved.
      toFocus.current = { id, direction };
    },
    onSettled: async () => {
      await refresh();
      flight.end();
    },
  });
  const { mutate } = write;
  const move = useCallback(
    (index: number, direction: Direction) => {
      const item = active[index];
      if (item === undefined || !flight.begin()) {
        return;
      }
      const next = moved(active, index, direction);
      show(next);
      toFocus.current = { id: item.id, direction };
      const place = next.findIndex(({ id }) => id === item.id) + 1;
      setSaid(m.styles_moved({ name: item.name, position: formatNumber(place), total: formatNumber(next.length) }));
      mutate({ id: item.id, direction, changed: outOfPlace(active, next) });
    },
    [active, flight, mutate, show],
  );
  useEffect(() => {
    const last = toFocus.current;
    // Only once the list holding the move has been drawn, and only if what moved is still in it.
    if (last === undefined || !active.some(({ id }) => id === last.id)) {
      return;
    }
    toFocus.current = undefined;
    const other: Direction = last.direction === "up" ? "down" : "up";
    const pressed = document.querySelector<HTMLButtonElement>(`#${moveButtonId(kind, last.id, last.direction)}`);
    const focused = document.activeElement;
    // Focus is put back only where the redraw took it away: off the page, or left on a disabled button.
    const lost =
      focused === null ||
      focused === document.body ||
      focused === pressed ||
      (focused instanceof HTMLButtonElement && focused.disabled);
    if (!lost) {
      return;
    }
    const target =
      pressed?.disabled === true
        ? document.querySelector<HTMLButtonElement>(`#${moveButtonId(kind, last.id, other)}`)
        : pressed;
    target?.focus();
  }, [active, kind]);
  return {
    move,
    pending: write.isPending ? write.variables : undefined,
    error: write.error,
    failedId: write.isError ? write.variables.id : undefined,
    said,
  };
}

export type { Kind, Move, Reorder, ReorderOptions };
export { moveButtonId, useReorder };
