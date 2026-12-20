import { useMutation, useQueryClient } from "@tanstack/react-query";
import { useCallback, useEffect, useRef, useState } from "react";

import { formatNumber } from "@/features/vip/vipFormat.ts";
import { useSingleFlight } from "@/lib/useSingleFlight.ts";
import { m } from "@/paraglide/messages.js";

import type { Direction, Style } from "./stylesQueries.ts";
import { moved, outOfPlace, savePositions, stylesQuery } from "./stylesQueries.ts";
import { useRefreshStyles } from "./useStyleWrites.ts";

/** The id of a style's arrow button, so focus can be put back on it after the list is redrawn. */
function moveButtonId(styleId: string, direction: Direction): string {
  return `style-${styleId}-${direction}`;
}

interface Move {
  styleId: string;
  direction: Direction;
}

interface Reorder {
  move: (index: number, direction: Direction) => void;
  /** The move on its way, for its button's spinner. */
  pending: Move | undefined;
  error: Error | null;
  /** What the last move did, for the screen reader: "… está agora na posição 2 de 3." */
  said: string | undefined;
}

/**
 * Moving a style one place. The new order shows at once (the cached list is rewritten), then the API is
 * told each changed position and the list is read again, which also undoes the order when a write
 * failed. One move at a time. Focus stays with the style that moved: on the arrow that was pressed, or
 * on the other one when the style reached an end and that arrow went disabled.
 */
function useReorder(studioSlug: string, active: readonly Style[], archived: readonly Style[]): Reorder {
  const queryClient = useQueryClient();
  const refresh = useRefreshStyles(studioSlug);
  const flight = useSingleFlight();
  // The move whose new order has not been drawn yet: its style takes focus once it is.
  const toFocus = useRef<Move>(undefined);
  const [said, setSaid] = useState<string>();
  const save = useMutation({
    mutationFn: async ({ changed }: Move & { changed: Style[] }) => {
      await savePositions(changed);
    },
    retry: false,
    onError: (_failure, { styleId, direction }) => {
      // The list is about to be read again and drawn in its old order: keep focus with the style.
      toFocus.current = { styleId, direction };
    },
    onSettled: async () => {
      await refresh();
      flight.end();
    },
  });
  const { mutate } = save;
  const move = useCallback(
    (index: number, direction: Direction) => {
      const style = active[index];
      if (style === undefined || !flight.begin()) {
        return;
      }
      const next = moved(active, index, direction);
      queryClient.setQueryData(stylesQuery(studioSlug).queryKey, [...next, ...archived]);
      toFocus.current = { styleId: style.id, direction };
      const place = next.findIndex(({ id }) => id === style.id) + 1;
      setSaid(m.styles_moved({ name: style.name, position: formatNumber(place), total: formatNumber(next.length) }));
      mutate({ styleId: style.id, direction, changed: outOfPlace(active, next) });
    },
    [active, archived, flight, mutate, queryClient, studioSlug],
  );
  useEffect(() => {
    const last = toFocus.current;
    // Only once the list holding the move has been drawn, and only if the style is still in it.
    if (last === undefined || !active.some(({ id }) => id === last.styleId)) {
      return;
    }
    toFocus.current = undefined;
    const other: Direction = last.direction === "up" ? "down" : "up";
    const pressed = document.querySelector<HTMLButtonElement>(`#${moveButtonId(last.styleId, last.direction)}`);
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
        ? document.querySelector<HTMLButtonElement>(`#${moveButtonId(last.styleId, other)}`)
        : pressed;
    target?.focus();
  }, [active]);
  return { move, pending: save.isPending ? save.variables : undefined, error: save.error, said };
}

export type { Move, Reorder };
export { moveButtonId, useReorder };
