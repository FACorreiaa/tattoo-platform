import { useCallback, useEffect } from "react";

import type { PublicIntake } from "./decline.ts";
import type { SentIntake } from "./sentIntakes.ts";
import { keepSent, useSent } from "./sentIntakes.ts";
import type { IntakeDraftStore } from "./useIntakeDraft.ts";
import { useIntakeDraft } from "./useIntakeDraft.ts";
import type { IntakeSession } from "./useIntakeSession.ts";
import { useIntakeSession } from "./useIntakeSession.ts";
import type { UseReferenceUploads } from "./useReferenceUploads.ts";
import { useReferenceUploads } from "./useReferenceUploads.ts";

interface IntakeWork {
  store: IntakeDraftStore;
  session: IntakeSession;
  uploads: UseReferenceUploads;
  /** What was sent, once it was: then the draft is gone. */
  sent: SentIntake | undefined;
}

/**
 * What the visitor has put in so far in this `visit`: the answers, the session at the studio and its images; or
 * what was sent of it.
 */
function useIntakeWork(slug: string, visit: string, intake: PublicIntake): IntakeWork {
  const { replyDays, styles } = intake;
  const store = useIntakeDraft(slug, styles);
  const session = useIntakeSession(slug, visit, store);
  const onArrived = useCallback(
    (missed: number) => {
      keepSent(visit, { already: true, missed, replyDays });
    },
    [replyDays, visit],
  );
  const uploads = useReferenceUploads(slug, session, { draft: store, onArrived });
  const { arrived } = uploads;
  const { isSentElsewhere } = store;
  useEffect(() => {
    const look = (): void => {
      if (isSentElsewhere()) {
        arrived();
      }
    };
    // Once now, for one that sent it as this form opened; the browser then tells of other tabs' changes only.
    look();
    globalThis.addEventListener("storage", look);
    // Nothing is told to a page the browser had put away.
    globalThis.addEventListener("pageshow", look);
    return () => {
      globalThis.removeEventListener("pageshow", look);
      globalThis.removeEventListener("storage", look);
    };
  }, [arrived, isSentElsewhere]);
  return { store, session, uploads, sent: useSent(visit) };
}

export type { IntakeWork };
export { useIntakeWork };
