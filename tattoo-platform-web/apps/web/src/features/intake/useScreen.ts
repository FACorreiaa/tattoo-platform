import { useLocation, useNavigate } from "@tanstack/react-router";
import { useCallback, useState } from "react";

import type { ScreenId, StepId } from "./steps.ts";
import { reachable, screenAfter, screenOf } from "./steps.ts";

interface ScreenNavigation {
  screen: ScreenId;
  go: (screen: ScreenId) => void;
  /** On from a finished step: to the next, or back to the summary when it was opened from there. */
  advance: () => void;
  /** Opens a step from the summary. */
  edit: (step: StepId) => void;
}

/**
 * Which screen shows, kept in the address's hash: a reload stays on its step, and the browser's back goes
 * to the step before. An address ahead of a step that is not `isDone` shows that step.
 */
function useScreen(isDone: (step: StepId) => boolean): ScreenNavigation {
  const hash = useLocation({ select: (location) => location.hash });
  const navigate = useNavigate();
  const [editing, setEditing] = useState(false);
  const screen = reachable(screenOf(hash), isDone);
  const go = useCallback(
    (next: ScreenId) => {
      void navigate({ to: ".", hash: next, hashScrollIntoView: false });
    },
    [navigate],
  );
  const advance = useCallback(() => {
    setEditing(false);
    go(editing ? "summary" : screenAfter(screen));
  }, [editing, go, screen]);
  const edit = useCallback(
    (step: StepId) => {
      setEditing(true);
      go(step);
    },
    [go],
  );
  return { screen, go, advance, edit };
}

export type { ScreenNavigation };
export { useScreen };
