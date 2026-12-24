import type { ComponentType } from "react";
import { useCallback, useEffect, useState } from "react";

interface Chunk<Props> {
  /** The component; undefined until its chunk is here. */
  Part: ComponentType<Props> | undefined;
  /** The last try did not bring it. */
  hasFailed: boolean;
  retry: () => void;
}

/**
 * A part of a page that comes in a chunk of its own, and that the page can stand without. Not with `React.lazy`, which
 * hands a chunk that did not load to the error boundary, in place of the whole page, and keeps the failure for good.
 * `load` must be the same function from one render to the next.
 */
function useChunk<Props>(load: () => Promise<ComponentType<Props>>): Chunk<Props> {
  const [tries, setTries] = useState(0);
  const [answer, setAnswer] = useState<{ part?: ComponentType<Props>; tries: number }>();
  useEffect(() => {
    let live = true;
    void (async () => {
      try {
        const part = await load();
        if (live) {
          setAnswer({ part, tries });
        }
      } catch {
        if (live) {
          setAnswer({ tries });
        }
      }
    })();
    return () => {
      live = false;
    };
  }, [load, tries]);
  const retry = useCallback(() => {
    setTries((count) => count + 1);
  }, []);
  const Part = answer?.part;
  return { Part, hasFailed: Part === undefined && answer?.tries === tries, retry };
}

export type { Chunk };
export { useChunk };
