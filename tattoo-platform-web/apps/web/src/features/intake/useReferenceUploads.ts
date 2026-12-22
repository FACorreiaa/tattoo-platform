import { useCallback, useEffect, useMemo, useRef, useState } from "react";

import { codeOf } from "@/lib/apiFailure.ts";
import type { PutFile } from "@/lib/storePut.ts";
import { putWithProgress } from "@/lib/storePut.ts";
import { m } from "@/paraglide/messages.js";

import { completeReference, createReference } from "./intakeApi.ts";
import type { ReferenceItem } from "./references.ts";
import { keptItems, MAX_REFERENCES, planAdd, sentIds, uploadFailure, withPatch } from "./references.ts";
import type { IntakeDraftStore } from "./useIntakeDraft.ts";
import type { IntakeSession } from "./useIntakeSession.ts";

interface UseReferenceUploads {
  items: readonly ReferenceItem[];
  /** Why the last pick was not taken, or not all of it. */
  refusal: string | undefined;
  /** The images went with their session: why, and what to do. Stands until one is added. */
  lost: string | undefined;
  /** The deployment has nowhere to put images (503 `uploads_unavailable`). */
  unavailable: boolean;
  add: (files: readonly File[]) => void;
  remove: (id: string) => void;
  /** Lets every image go, saying why: they belonged to a session that is over. */
  startOver: (why: string) => void;
}

interface ReferenceOptions {
  /** Where the ids of the images sent are kept. */
  draft: IntakeDraftStore;
  /** How a file reaches the blob store; tests pass their own. */
  put?: PutFile | undefined;
}

/** Numbers the images added in this visit, so each has an id before the API gives it one. */
let added = 0;

interface ItemList {
  items: readonly ReferenceItem[];
  current: () => readonly ReferenceItem[];
  /** Replaces the list, and keeps the ids of the images sent in the draft. */
  change: (next: readonly ReferenceItem[]) => void;
  /** The signal that stops the image `id`: when it is removed, or the page is left. */
  start: (id: string) => AbortSignal;
  remove: (id: string) => void;
}

/** Stops an image that is on its way, and lets its local file go. */
function drop(item: ReferenceItem | undefined, controllers: Map<string, AbortController>): void {
  if (item === undefined) {
    return;
  }
  controllers.get(item.id)?.abort();
  controllers.delete(item.id);
  if (item.preview !== undefined) {
    URL.revokeObjectURL(item.preview);
  }
}

/** The images, latest first to know (work ends between renders), stopped and let go when the page is left. */
function useItemList({ current: currentDraft, update }: IntakeDraftStore): ItemList {
  const [items, setItems] = useState(() => keptItems(currentDraft().references));
  const latest = useRef(items);
  const controllers = useRef(new Map<string, AbortController>());
  const current = useCallback(() => latest.current, []);
  const change = useCallback(
    (next: readonly ReferenceItem[]) => {
      latest.current = next;
      setItems(next);
      const references = sentIds(next);
      if (references.join(",") !== currentDraft().references.join(",")) {
        update({ references });
      }
    },
    [currentDraft, update],
  );
  const start = useCallback((id: string) => {
    const controller = new AbortController();
    controllers.current.set(id, controller);
    return controller.signal;
  }, []);
  const remove = useCallback(
    (id: string) => {
      drop(
        latest.current.find((item) => item.id === id),
        controllers.current,
      );
      change(latest.current.filter((item) => item.id !== id));
    },
    [change],
  );
  useEffect(() => {
    // The images at the time of leaving, read through the same ref when the cleanup runs.
    const list = latest;
    const running = controllers.current;
    return () => {
      for (const item of list.current) {
        drop(item, running);
      }
    };
  }, []);
  return useMemo(() => ({ items, current, change, start, remove }), [items, current, change, start, remove]);
}

interface SenderDeps {
  slug: string;
  session: IntakeSession;
  put: PutFile;
  list: ItemList;
  startOver: (why: string) => void;
  onUnavailable: () => void;
}

/** One image's way to the studio: the session, the upload, the `PUT` of the file, and saying it is done. */
function useSender({
  slug,
  session,
  put,
  list,
  startOver,
  onUnavailable,
}: SenderDeps): (id: string, file: File) => Promise<void> {
  const { ensure, renew } = session;
  const { current, change, start, remove } = list;
  const failed = useCallback(
    (id: string, token: string, error: unknown) => {
      const code = codeOf(error);
      if (code === "uploads_unavailable") {
        remove(id);
        onUnavailable();
      } else if (code === "intake_session_invalid" || code === "too_many_uploads") {
        // Either way this session takes no more images, and the ones it has go with it.
        renew(token);
        startOver(code === "too_many_uploads" ? m.intake_refs_spent() : m.intake_refs_lost());
      } else {
        change(withPatch(current(), id, { state: "failed", error: uploadFailure(error) }));
      }
    },
    [change, current, onUnavailable, remove, renew, startOver],
  );
  return useCallback(
    async (id: string, file: File) => {
      const signal = start(id);
      const onProgress = (progress: number): void => {
        if (!signal.aborted) {
          change(withPatch(current(), id, { progress }));
        }
      };
      let token = "";
      try {
        token = await ensure();
        signal.throwIfAborted();
        const { mediaId, uploadUrl: url, uploadHeaders: headers } = await createReference(slug, token, file);
        signal.throwIfAborted();
        await put({ url, headers, file, signal, onProgress });
        signal.throwIfAborted();
        await completeReference(slug, token, mediaId);
        signal.throwIfAborted();
        change(withPatch(current(), id, { state: "sent", mediaId }));
      } catch (error) {
        if (!signal.aborted) {
          failed(id, token, error);
        }
      }
    },
    [change, current, ensure, failed, put, slug, start],
  );
}

/**
 * The visitor's reference images: per file `createIntakeUpload`, a `PUT` of the file (progress through
 * `XMLHttpRequest`) and `completeIntakeUpload`. Previews are the local files, never fetched. Leaving the page
 * stops what is on its way.
 */
function useReferenceUploads(
  slug: string,
  session: IntakeSession,
  { draft, put = putWithProgress }: ReferenceOptions,
): UseReferenceUploads {
  const list = useItemList(draft);
  const [refusal, setRefusal] = useState<string>();
  const [lost, setLost] = useState<string>();
  const [unavailable, setUnavailable] = useState(false);
  const { items, current, change, remove: removeItem } = list;

  const startOver = useCallback(
    (why: string) => {
      for (const { id } of current()) {
        removeItem(id);
      }
      setLost(why);
    },
    [current, removeItem],
  );
  const onUnavailable = useCallback(() => {
    setUnavailable(true);
  }, []);
  const send = useSender({ slug, session, put, list, startOver, onUnavailable });

  const add = useCallback(
    (files: readonly File[]) => {
      const plan = planAdd(files, MAX_REFERENCES - current().length);
      setRefusal(plan.refusal);
      if (plan.accepted.length > 0) {
        setLost(undefined);
      }
      for (const file of plan.accepted) {
        added += 1;
        const id = `added-${added}`;
        change([...current(), { id, preview: URL.createObjectURL(file), state: "uploading", progress: 0 }]);
        void send(id, file);
      }
    },
    [change, current, send],
  );
  const remove = useCallback(
    (id: string) => {
      setRefusal(undefined);
      removeItem(id);
    },
    [removeItem],
  );
  return { items, refusal, lost, unavailable, add, remove, startOver };
}

export type { UseReferenceUploads };
export { useReferenceUploads };
