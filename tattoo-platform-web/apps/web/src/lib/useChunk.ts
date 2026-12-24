import type { ComponentType } from "react";
import { useEffect, useState } from "react";

interface Chunk<Props> {
  /** The component; undefined until its chunk is here. */
  Part?: ComponentType<Props>;
  /** It did not come. */
  hasFailed?: true;
}

const WAITING = {};
/** The parts that came, by what loaded them. */
const arrived = new WeakMap<object, unknown>();

/**
 * A part of a page that comes in a chunk of its own, and that the page can stand without. Not with `React.lazy`, which
 * hands a chunk that did not load to the error boundary, in place of the whole page, and keeps the failure for good.
 * `load` must be the same function from one render to the next: a new one is a new try. A part that came once is there
 * from the first render, as `React.lazy`'s is: a page gone back to is then as tall as it was, and can be scrolled to
 * where it was.
 */
function useChunk<Props>(load: () => Promise<ComponentType<Props>>): Chunk<Props> {
  const [answer, setAnswer] = useState<{ load: unknown; chunk: Chunk<Props> } | undefined>(() => {
    // oxlint-disable-next-line typescript/no-unsafe-type-assertion -- set below, from this same `load`
    const chunk = arrived.get(load) as Chunk<Props> | undefined;
    return chunk === undefined ? undefined : { load, chunk };
  });
  useEffect(() => {
    let live = true;
    void (async () => {
      let chunk: Chunk<Props> = { hasFailed: true };
      try {
        chunk = { Part: await load() };
        arrived.set(load, chunk);
      } catch {
        // Without its part the page still says all the rest.
      }
      if (live) {
        setAnswer({ load, chunk });
      }
    })();
    return () => {
      live = false;
    };
  }, [load]);
  return answer?.load === load ? answer.chunk : WAITING;
}

export { useChunk };
