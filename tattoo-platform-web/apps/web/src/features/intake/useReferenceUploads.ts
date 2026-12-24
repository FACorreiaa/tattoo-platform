import { useCallback, useEffect, useMemo, useRef, useState } from "react";

import { codeOf } from "@/lib/apiFailure.ts";
import type { PutFile } from "@/lib/storePut.ts";
import { m } from "@/paraglide/messages.js";

import { hasArrived, SESSION_OVER } from "./arrival.ts";
import type { UploadCode } from "./loadSendReference.ts";
import { loadSendReference } from "./loadSendReference.ts";
import type { ReferenceItem } from "./references.ts";
import { cutText, keptItems, MAX_REFERENCES, planAdd, sentIds, withPatch } from "./references.ts";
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
  /** The intake turned out to have arrived: lets the images and the draft go, and tells `onArrived`. */
  arrived: () => void;
}

interface ReferenceOptions {
  /** Where the ids of the images sent are kept. */
  draft: IntakeDraftStore;
  /**
   * An upload (`hasArrived`), or another tab, said that the intake had arrived: how many images here did not go with it.
   * The draft is cleared by then.
   */
  onArrived: (missed: number) => void;
  /** How a file reaches the blob store; tests pass their own. */
  put?: PutFile | undefined;
}

/** Numbers the images added in this visit, so each has an id before the API gives it one. */
let added = 0;

interface ItemList {
  items: readonly ReferenceItem[];
  current: () => readonly ReferenceItem[];
  /** Replaces the list, and keeps the ids of the images sent in the draft, with how many are not. */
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
      const unsent = next.length - references.length || undefined;
      const kept = currentDraft();
      if (references.join(",") !== kept.references.join(",") || unsent !== kept.unsent) {
        update({ references, unsent });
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
  put: PutFile | undefined;
  list: ItemList;
  draft: IntakeDraftStore;
  startOver: (why: string) => void;
  onArrived: () => void;
  onUnavailable: () => void;
}

/** One image on its way: its number in the list, its file, and what stops it. */
interface Sending {
  id: string;
  file: File;
  signal: AbortSignal;
}

/** One image's way to the studio: the code that sends it, the session, the upload and the `PUT` of the file. */
function useSender({
  slug,
  session,
  put,
  list,
  draft,
  startOver,
  onArrived,
  onUnavailable,
}: SenderDeps): (id: string, file: File) => Promise<void> {
  const { ensure, renew } = session;
  const { current, change, start, remove } = list;
  /** Whether `error` was about the session or the deployment, which is then dealt with, and not about the image. */
  const isPastImage = useCallback(
    (id: string, token: string, error: unknown): boolean => {
      const code = codeOf(error);
      if (hasArrived(code, token, draft.current())) {
        onArrived();
      } else if (code === "uploads_unavailable") {
        remove(id);
        onUnavailable();
      } else if (code === SESSION_OVER || code === "too_many_uploads") {
        // Either way this session takes no more images, and the ones it has go with it.
        renew(token);
        startOver(code === "too_many_uploads" ? m.intake_refs_spent() : m.intake_refs_lost());
      } else {
        return false;
      }
      return true;
    },
    [draft, onArrived, onUnavailable, remove, renew, startOver],
  );
  const patch = useCallback(
    ({ id, signal }: Sending, next: Partial<ReferenceItem>) => {
      if (!signal.aborted) {
        change(withPatch(current(), id, next));
      }
    },
    [change, current],
  );
  const send = useCallback(
    async (sending: Sending, { sendReference, uploadFailure }: UploadCode) => {
      const { id, file, signal } = sending;
      const onProgress = (progress: number): void => {
        patch(sending, { progress });
      };
      let token = "";
      try {
        token = await ensure();
        signal.throwIfAborted();
        const mediaId = await sendReference({ slug, token, file, signal, onProgress, put });
        patch(sending, { state: "sent", mediaId });
      } catch (error) {
        if (!signal.aborted && !isPastImage(id, token, error)) {
          patch(sending, { state: "failed", error: uploadFailure(error) });
        }
      }
    },
    [ensure, isPastImage, patch, put, slug],
  );
  return useCallback(
    async (id: string, file: File) => {
      const sending = { id, file, signal: start(id) };
      const code = await loadSendReference();
      if (code === undefined) {
        patch(sending, { state: "failed", error: m.intake_refs_error_reload() });
      } else if (!sending.signal.aborted) {
        await send(sending, code);
      }
    },
    [patch, send, start],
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
  { draft, onArrived, put }: ReferenceOptions,
): UseReferenceUploads {
  const list = useItemList(draft);
  const [refusal, setRefusal] = useState<string>();
  // An earlier visit, or the page before a change of language, was left with images on their way.
  const [lost, setLost] = useState(() => cutText(draft.current().unsent));
  const [unavailable, setUnavailable] = useState(false);
  const { items, current, change, remove: removeItem } = list;

  const removeAll = useCallback(() => {
    for (const { id } of current()) {
      removeItem(id);
    }
  }, [current, removeItem]);
  const startOver = useCallback(
    (why: string) => {
      removeAll();
      setLost(why);
    },
    [removeAll],
  );
  const arrived = useCallback(() => {
    // The others on their way are stopped with their images, so this is found out once.
    const missed = current().filter(({ state }) => state !== "sent").length;
    removeAll();
    draft.clear();
    onArrived(missed);
  }, [current, draft, onArrived, removeAll]);
  const onUnavailable = useCallback(() => {
    setUnavailable(true);
  }, []);
  const send = useSender({ slug, session, put, list, draft, startOver, onArrived: arrived, onUnavailable });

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
  return { items, refusal, lost, unavailable, add, remove, startOver, arrived };
}

export type { UseReferenceUploads };
export { useReferenceUploads };
