import { useCallback, useMemo, useRef, useState } from "react";

import type { IntakeDraft } from "./draftStorage.ts";
import { EMPTY_DRAFT, forgetDraft, readDraft, writeDraft } from "./draftStorage.ts";

interface IntakeDraftStore {
  draft: IntakeDraft;
  /** The latest draft, for work that finishes between renders (an upload, a new session). */
  current: () => IntakeDraft;
  update: (patch: Partial<IntakeDraft>) => void;
  /** Forgets the draft, here and in the browser: the intake was sent. */
  clear: () => void;
}

/**
 * The visitor's unfinished intake at one studio, kept in the browser between visits. Its slug does not
 * change under it: the page is keyed on it.
 */
function useIntakeDraft(slug: string): IntakeDraftStore {
  const [draft, setDraft] = useState(() => readDraft(slug));
  const latest = useRef(draft);
  const current = useCallback(() => latest.current, []);
  const update = useCallback(
    (patch: Partial<IntakeDraft>) => {
      latest.current = { ...latest.current, ...patch };
      setDraft(latest.current);
      writeDraft(slug, latest.current);
    },
    [slug],
  );
  const clear = useCallback(() => {
    latest.current = EMPTY_DRAFT;
    setDraft(EMPTY_DRAFT);
    forgetDraft(slug);
  }, [slug]);
  return useMemo(() => ({ draft, current, update, clear }), [draft, current, update, clear]);
}

export type { IntakeDraftStore };
export { useIntakeDraft };
