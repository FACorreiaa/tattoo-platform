import { useCallback, useMemo, useRef } from "react";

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

/** The visitor's session at the studio, kept in `draft`. Uploads and the submit go through it. */
function useIntakeSession(slug: string, { draft, current, update }: IntakeDraftStore): IntakeSession {
  // One start for everyone who asks while it is on its way: images are added several at a time.
  const starting = useRef<Promise<string>>(undefined);
  const ensure = useCallback((): Promise<string> => {
    const { token } = current();
    if (token !== undefined) {
      return Promise.resolve(token);
    }
    const start = async (): Promise<string> => {
      try {
        const { token: fresh, expiresAt } = await startSession(slug);
        update({ token: fresh, expiresAt, unanswered: undefined });
        starting.current = undefined;
        return fresh;
      } catch (error) {
        starting.current = undefined;
        throw error;
      }
    };
    starting.current ??= start();
    return starting.current;
  }, [current, slug, update]);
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
