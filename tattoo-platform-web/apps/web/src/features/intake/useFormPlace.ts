import { useNavigate, useRouter } from "@tanstack/react-router";
import { useCallback, useMemo } from "react";

import type { ScreenId, StepId } from "./steps.ts";
import { screenOf, stepsFor } from "./steps.ts";
import { isFormPath, useFormLocation } from "./useFormLocation.ts";
import { useGoBack } from "./useGoBack.ts";

/**
 * What the browser's history keeps with each of the form's entries: `visit` is the form they belong to, and
 * `trail` the screens behind this one. An entry can also be a decline screen over its step (`declined`), or a
 * step opened from the summary (`editing`).
 */
interface Place {
  visit: string;
  trail: readonly ScreenId[];
  mark?: "declined" | "editing" | undefined;
}

declare module "@tanstack/react-router" {
  interface HistoryState {
    intake?: Place;
  }
}

interface FormPlace extends Place {
  /** The form's steps, in order. */
  steps: readonly StepId[];
  /** The guest artist in the address, which may be none or anything. */
  artist: string | undefined;
  /** The screen the address names. */
  named: ScreenId;
  /** Opens a screen in front of this one. */
  open: (screen: ScreenId, mark?: Place["mark"]) => void;
  /** Back to a screen behind this one, as the browser's back would; in place of this one when it is not there. */
  backTo: (screen: ScreenId) => void;
  /** Names another screen in the address, in place of this one. */
  rename: (screen: ScreenId) => void;
  /** Back to the form's first entry, so that one more back leaves it. */
  rewind: () => void;
}

/** An entry's place: one the form did not make is the start of a visit, known by the entry's own key. */
function placeOf({ intake, __TSR_key: key = "" }: { intake?: Place; __TSR_key?: string }): Place {
  return intake ?? { visit: key, trail: [] };
}

/**
 * Where the visitor is in the form, by the browser's history, and the ways to move in it. Once they are on their
 * way to another page nothing moves: it would bring them back.
 */
function useFormPlace(slug: string, offersStyles: boolean): FormPlace {
  const steps = stepsFor(offersStyles);
  const { hash, search, state } = useFormLocation(slug);
  const { artist } = search as { artist?: string };
  const navigate = useNavigate();
  const { history } = useRouter();
  const goBack = useGoBack(history);
  // Read when asked, not when rendered: a send that ends later finds the visitor where they are by then.
  const here = useCallback(() => {
    const { location } = history;
    return isFormPath(location.pathname, slug)
      ? { ...placeOf(location.state), named: screenOf(steps, location.hash.replace("#", "")) }
      : undefined;
  }, [history, slug, steps]);
  const open = useCallback(
    (next: ScreenId, mark?: Place["mark"]) => {
      const at = here();
      if (at === undefined) {
        return;
      }
      const intake = { visit: at.visit, trail: [...at.trail, at.named], mark };
      void navigate({ to: ".", search: true, hash: next, hashScrollIntoView: false, state: { intake } });
    },
    [here, navigate],
  );
  const rename = useCallback(
    (next: ScreenId) => {
      const at = here();
      if (at === undefined) {
        return;
      }
      const intake = { visit: at.visit, trail: at.trail, mark: at.mark === "declined" ? undefined : at.mark };
      void navigate({ to: ".", search: true, hash: next, hashScrollIntoView: false, replace: true, state: { intake } });
    },
    [here, navigate],
  );
  const backTo = useCallback(
    (target: ScreenId) => {
      const at = here();
      if (at === undefined || (at.named === target && at.mark !== "declined")) {
        return;
      }
      const behind = at.trail.lastIndexOf(target);
      if (behind === -1) {
        rename(target);
      } else {
        goBack(at.trail.length - behind);
      }
    },
    [goBack, here, rename],
  );
  const rewind = useCallback(() => {
    const behind = here()?.trail.length ?? 0;
    if (behind > 0) {
      goBack(behind);
    }
  }, [goBack, here]);
  const { visit, trail, mark } = placeOf(state);
  return useMemo(
    () => ({ artist, steps, visit, trail, mark, named: screenOf(steps, hash), open, backTo, rename, rewind }),
    [artist, steps, visit, trail, mark, hash, open, backTo, rename, rewind],
  );
}

export type { FormPlace };
export { useFormPlace };
