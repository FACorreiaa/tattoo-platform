import { useCallback, useMemo, useRef, useState } from "react";

import type { PublicIntake } from "./decline.ts";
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

/** The styles a studio offers. */
type Styles = PublicIntake["styles"];

/** `id` while the studio offers that style; a stored one may be gone by now. */
function offered(id: string, styles: Styles): string {
  return styles.some((style) => style.id === id) ? id : "";
}

function openDraft(slug: string, styles: Styles): IntakeDraft {
  const draft = readDraft(slug);
  return { ...draft, styleId: offered(draft.styleId, styles), stylePick: offered(draft.stylePick, styles) };
}

/**
 * The visitor's unfinished intake at one studio, kept in the browser between visits. Its slug does not
 * change under it: the page is keyed on it. `styles` are the ones it opens with.
 */
function useIntakeDraft(slug: string, styles: Styles): IntakeDraftStore {
  const [draft, setDraft] = useState(() => openDraft(slug, styles));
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
