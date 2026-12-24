import type { ComponentType, ReactElement } from "react";
import { createElement, useCallback, useEffect, useRef, useState } from "react";

import { Button } from "@/components/ui/button.tsx";
import { useChunk } from "@/lib/useChunk.ts";
import { m } from "@/paraglide/messages.js";
import { SHADCN_VARIANT } from "@/ui/buttonStyles.ts";
import { ErrorNote } from "@/ui/ErrorNote.tsx";

interface LatePartProps<Props> {
  /** Loads the part's chunk; the same function from one render to the next. */
  load: () => Promise<ComponentType<Props>>;
  /** What the part is given. */
  props: Props;
  /** What is said in its place when it does not load. */
  missing: string;
}

/**
 * A part of a public page in its own chunk, which people come for: if it does not load the rest of the page stays, and
 * this says what is missing and asks for it again.
 */
function LatePart<Props extends object>({
  load: loadPart,
  props,
  missing,
}: LatePartProps<Props>): ReactElement | undefined {
  const [load, setLoad] = useState(() => loadPart);
  const { Part, hasFailed = false } = useChunk(load);
  const hasPressed = load !== loadPart;
  const root = useRef<HTMLDivElement>(null);
  const press = useCallback(() => {
    // Another function, for another try.
    setLoad(() => () => loadPart());
  }, [loadPart]);
  // From the button that was pressed to what took its place.
  useEffect(() => {
    if (hasPressed && Part !== undefined) {
      (root.current?.querySelector<HTMLElement>("a, button") ?? root.current)?.focus();
    }
  }, [hasPressed, Part]);
  if (Part !== undefined) {
    return (
      <div ref={root} tabIndex={-1}>
        {createElement(Part, props)}
      </div>
    );
  }
  return hasFailed || hasPressed ? (
    <div className="flex flex-col items-start gap-4">
      {hasFailed ? <ErrorNote>{missing}</ErrorNote> : undefined}
      {/* shadcn's own: the spinner of `ui/Button` would be in the first load of every studio's page, for this alone. */}
      <Button variant={SHADCN_VARIANT.ghost} aria-busy={!hasFailed} onClick={press}>
        {hasFailed ? m.common_retry() : m.common_loading()}
      </Button>
    </div>
  ) : undefined;
}

export { LatePart };
