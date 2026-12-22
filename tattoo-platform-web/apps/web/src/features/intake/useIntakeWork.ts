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
}

/** What the visitor has put in so far: the answers, the session at the studio and its images. */
function useIntakeWork(slug: string): IntakeWork {
  const store = useIntakeDraft(slug);
  const session = useIntakeSession(slug, store);
  const uploads = useReferenceUploads(slug, session, { draft: store });
  return { store, session, uploads };
}

export type { IntakeWork };
export { useIntakeWork };
