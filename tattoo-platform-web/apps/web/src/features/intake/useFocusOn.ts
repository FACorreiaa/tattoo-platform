import type { RefObject } from "react";
import { useEffect, useRef } from "react";

const PROBLEM = '[aria-invalid="true"], [data-needs-answer]';

/**
 * Moves focus when the visitor is taken somewhere: each time `view` changes, to the first problem inside
 * `root` when `hasProblem`, else to its heading. Not on the first view: the page has just opened.
 */
function useFocusOn(root: RefObject<HTMLElement | null>, view: string, hasProblem: boolean): void {
  const seen = useRef(view);
  // Back would put the page where it was scrolled to, away from what has the focus.
  useEffect(() => {
    globalThis.history.scrollRestoration = "manual";
    return () => {
      globalThis.history.scrollRestoration = "auto";
    };
  }, []);
  useEffect(() => {
    if (seen.current === view) {
      return;
    }
    seen.current = view;
    const problem = hasProblem ? root.current?.querySelector<HTMLElement>(PROBLEM) : undefined;
    (problem ?? root.current?.querySelector<HTMLElement>("h1"))?.focus();
  }, [hasProblem, root, view]);
}

export { useFocusOn };
