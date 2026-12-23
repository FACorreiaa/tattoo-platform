import { useCallback, useMemo, useRef, useState } from "react";

import type { PublicIntake } from "./decline.ts";
import type { IntakeDraft } from "./draftStorage.ts";
import {
  EMPTY_DRAFT,
  forgetOwnDraft,
  markSent,
  readDraft,
  wasSent,
  withSharedSession,
  writeDraft,
} from "./draftStorage.ts";

interface IntakeDraftStore {
  draft: IntakeDraft;
  /** The latest draft, for work that finishes between renders (an upload, a new session). */
  current: () => IntakeDraft;
  /** Changes the draft, here and in the browser, and takes up the session another tab started for it. */
  update: (patch: Partial<IntakeDraft>) => void;
  /** Forgets the draft, here and in the browser: the intake was sent. */
  clear: () => void;
  /** Whether another tab has sent this draft. */
  isSentElsewhere: () => boolean;
}

/** A name no other draft in this browser has. */
function newId(): string {
  return `${Date.now()}-${Math.random()}`;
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
      const id = latest.current.id ?? newId();
      latest.current = { ...withSharedSession(slug, { ...latest.current, id }), ...patch };
      setDraft(latest.current);
      if (!wasSent(slug, id)) {
        writeDraft(slug, latest.current);
      }
    },
    [slug],
  );
  const clear = useCallback(() => {
    const { id } = latest.current;
    if (id !== undefined) {
      markSent(slug, id);
    }
    latest.current = EMPTY_DRAFT;
    setDraft(EMPTY_DRAFT);
    forgetOwnDraft(slug, id);
  }, [slug]);
  const isSentElsewhere = useCallback(() => wasSent(slug, latest.current.id), [slug]);
  return useMemo(
    () => ({ draft, current, update, clear, isSentElsewhere }),
    [draft, current, update, clear, isSentElsewhere],
  );
}

export type { IntakeDraftStore };
export { useIntakeDraft };
