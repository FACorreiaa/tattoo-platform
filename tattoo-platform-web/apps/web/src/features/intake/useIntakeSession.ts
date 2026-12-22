import { useCallback, useMemo } from "react";

import { draftOnPage } from "./formOnPage.ts";
import { startSession } from "./intakeApi.ts";
import type { IntakeDraftStore } from "./useIntakeDraft.ts";

interface IntakeSession {
  /** The session's token, once one was needed. */
  token: string | undefined;
  /** The token, starting a session the first time. Throws the API's refusal (`too_many_sessions`). */
  ensure: () => Promise<string>;
  /**
   * The API refused `dead` (401 `intake_session_invalid`): forgets it, so that the next `ensure` starts a new
   * session. False when it was forgotten already, by another request it refused.
   */
  renew: (dead: string) => boolean;
}

/**
 * The session start on its way in each visit (`useFormPlace`). One for everyone who asks meanwhile: images are added
 * several at a time, and a change of language puts another form on the page.
 */
const starting = new Map<string, Promise<string>>();

/** Starts a session and keeps it in the draft of whichever form is on the page by then. */
async function start(slug: string, visit: string, own: IntakeDraftStore): Promise<string> {
  try {
    const { token, expiresAt } = await startSession(slug);
    draftOnPage(visit, own).update({ token, expiresAt, unanswered: undefined });
    return token;
  } finally {
    starting.delete(visit);
  }
}

/** The visitor's session at the studio, kept in the draft. Uploads and the submit go through it. */
function useIntakeSession(slug: string, visit: string, store: IntakeDraftStore): IntakeSession {
  const { draft, current, update } = store;
  const ensure = useCallback((): Promise<string> => {
    const { token } = current();
    if (token !== undefined) {
      return Promise.resolve(token);
    }
    const started = starting.get(visit) ?? start(slug, visit, store);
    starting.set(visit, started);
    return started;
  }, [current, slug, store, visit]);
  const renew = useCallback(
    (dead: string) => {
      if (current().token !== dead) {
        return false;
      }
      update({ token: undefined, expiresAt: undefined, unanswered: undefined });
      return true;
    },
    [current, update],
  );
  const { token } = draft;
  return useMemo(() => ({ token, ensure, renew }), [token, ensure, renew]);
}

export type { IntakeSession };
export { useIntakeSession };
