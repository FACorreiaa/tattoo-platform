import { useLocation, useNavigate, useRouter } from "@tanstack/react-router";
import { useCallback, useMemo } from "react";

import type { ScreenId, StepId } from "./steps.ts";
import { screenOf, stepsFor } from "./steps.ts";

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

/** Where the visitor is in the form, by the browser's history, and the ways to move in it. */
function useFormPlace(offersStyles: boolean): FormPlace {
  const steps = stepsFor(offersStyles);
  const { hash, state } = useLocation();
  const navigate = useNavigate();
  const { history } = useRouter();
  // Read when asked, not when rendered: a send that ends later finds the visitor where they are by then.
  const here = useCallback(() => {
    const { location } = history;
    return { ...placeOf(location.state), named: screenOf(steps, location.hash.replace("#", "")) };
  }, [history, steps]);
  const open = useCallback(
    (next: ScreenId, mark?: Place["mark"]) => {
      const { visit, trail, named } = here();
      const intake = { visit, trail: [...trail, named], mark };
      void navigate({ to: ".", hash: next, hashScrollIntoView: false, state: { intake } });
    },
    [here, navigate],
  );
  const rename = useCallback(
    (next: ScreenId) => {
      const { visit, trail, mark } = here();
      const intake = { visit, trail, mark: mark === "declined" ? undefined : mark };
      void navigate({ to: ".", hash: next, hashScrollIntoView: false, replace: true, state: { intake } });
    },
    [here, navigate],
  );
  const backTo = useCallback(
    (target: ScreenId) => {
      const { trail, named, mark } = here();
      const at = trail.lastIndexOf(target);
      if (named === target && mark !== "declined") {
        return;
      }
      if (at === -1) {
        rename(target);
      } else {
        history.go(at - trail.length);
      }
    },
    [here, history, rename],
  );
  const rewind = useCallback(() => {
    const { trail } = here();
    if (trail.length > 0) {
      history.go(-trail.length);
    }
  }, [here, history]);
  const { visit, trail, mark } = placeOf(state);
  return useMemo(
    () => ({ steps, visit, trail, mark, named: screenOf(steps, hash), open, backTo, rename, rewind }),
    [steps, visit, trail, mark, hash, open, backTo, rename, rewind],
  );
}

export type { FormPlace };
export { useFormPlace };
