import type { ComponentType, ReactElement } from "react";
import { createElement } from "react";

import { useChunk } from "@/lib/useChunk.ts";
import { m } from "@/paraglide/messages.js";
import { ErrorNote } from "@/ui/ErrorNote.tsx";

interface LatePartProps<Props> {
  /** Loads the part's chunk; the same function from one render to the next. */
  load: () => Promise<ComponentType<Props>>;
  /** What the part is given. */
  props: Props;
  /** What is said in its place when it does not load. */
  missing: string;
  /** What stands in its place meanwhile, when anything does. */
  waiting?: ReactElement;
}

/**
 * A part of a public page in its own chunk, which people come for: if it does not load the rest of the page stays, and
 * this says what is missing, with a link that opens the page again. Not a button that imports it once more: a browser
 * may keep the failure for as long as the page is open, and the button would be in every studio page's first load.
 */
function LatePart<Props extends object>({
  load,
  props,
  missing,
  waiting,
}: LatePartProps<Props>): ReactElement | undefined {
  const { Part, hasFailed = false } = useChunk(load);
  if (Part !== undefined) {
    return createElement(Part, props);
  }
  if (!hasFailed) {
    return waiting;
  }
  // The address without its fragment, which alone would only scroll; with the gallery's filter.
  const { pathname, search } = globalThis.location;
  return (
    <div className="flex flex-col items-start gap-2">
      <ErrorNote>{missing}</ErrorNote>
      <a
        href={`${pathname}${search}`}
        className="inline-flex min-h-11 items-center text-base text-primary-text underline decoration-1 underline-offset-4"
      >
        {m.common_reload()}
      </a>
    </div>
  );
}

export { LatePart };
