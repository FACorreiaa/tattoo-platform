import type { Dispatch, RefObject, SetStateAction } from "react";
import { useCallback, useEffect, useMemo, useRef, useState } from "react";

import { codeOf } from "@/lib/apiFailure.ts";
import type { PutFile } from "@/lib/storePut.ts";
import { putWithProgress } from "@/lib/storePut.ts";
import { m } from "@/paraglide/messages.js";

import type { MediaKind } from "./portfolioQueries.ts";
import { portfolioFailureMessage } from "./portfolioQueries.ts";
import { displaced, planAdd, revoke, withAdded, withPatch } from "./uploadList.ts";
import type { ItemPatch, UploadItem, UploadState } from "./uploadSteps.ts";
import { pollUntilSettled, sendFile } from "./uploadSteps.ts";

interface UploadOptions {
  /** The images already there, such as a saved post's, in order. Any still processing is polled. */
  initial?: readonly UploadItem[] | undefined;
  /**
   * At most this many images. With 1 (a logo or a cover), a new file replaces the current image once it is
   * ready; until then, and if it is refused or fails, the current image stays.
   */
  max?: number | undefined;
  /** How the file reaches the blob store; tests pass their own. */
  put?: PutFile | undefined;
  /**
   * False when `/me` already says the server cannot take uploads (ruling T26): the uploader is unavailable
   * from the start and `add` sends nothing. Defaults to true; a 503 still makes it unavailable later.
   */
  available?: boolean | undefined;
}

interface UseUpload {
  items: readonly UploadItem[];
  /** Uploads each file, or refuses it at once, in the API's words, if the browser can already tell. */
  add: (files: readonly File[]) => void;
  remove: (id: string) => void;
  /** Moves an image to `toIndex`, counted in the list as it is now. */
  move: (id: string, toIndex: number) => void;
  /** After the two-minute stop: polls the media again. It never uploads or completes anything again. */
  pollAgain: (id: string) => void;
  /** The server has no blob store (503 `uploads_unavailable`): nothing can be uploaded for now. */
  unavailable: boolean;
}

type SetItems = Dispatch<SetStateAction<readonly UploadItem[]>>;

/** Applies `patch` to the item `id` through the updater, so it lands on the latest list, never a stale one. */
function patchItem(setItems: SetItems, id: string, change: { patch: ItemPatch; single: boolean }): void {
  setItems((current) => withPatch(current, id, change));
}

function moved(items: readonly UploadItem[], id: string, toIndex: number): readonly UploadItem[] {
  const moving = items.find((item) => item.id === id);
  if (moving === undefined || toIndex < 0 || toIndex >= items.length) {
    return items;
  }
  const rest = items.filter((item) => item.id !== id);
  return [...rest.slice(0, toIndex), moving, ...rest.slice(toIndex)];
}

/** One abort controller per item that has work running: starting new work for it stops the old. */
interface Controllers {
  start: (id: string) => AbortSignal;
  stop: (id: string) => void;
  running: (id: string) => boolean;
  stopAll: () => void;
}

function useControllers(): Controllers {
  const controllers = useRef(new Map<string, AbortController>());
  return useMemo(
    () => ({
      start: (id) => {
        controllers.current.get(id)?.abort();
        const controller = new AbortController();
        controllers.current.set(id, controller);
        return controller.signal;
      },
      stop: (id) => {
        controllers.current.get(id)?.abort();
        controllers.current.delete(id);
      },
      running: (id) => controllers.current.has(id),
      stopAll: () => {
        for (const controller of controllers.current.values()) {
          controller.abort();
        }
        controllers.current.clear();
      },
    }),
    [],
  );
}

/** The images that came still processing are polled from the start; everything stops on unmount. */
function useResumeAndStop(
  latest: RefObject<readonly UploadItem[]>,
  work: Controllers,
  poll: (id: string, mediaId: string, waitFirst: boolean) => Promise<void>,
): void {
  useEffect(() => {
    // The list at unmount, not at mount: it is read through the same ref when the cleanup runs.
    const list = latest;
    for (const item of list.current) {
      if (item.state === "processing" && item.mediaId !== undefined && !work.running(item.id)) {
        void poll(item.id, item.mediaId, true);
      }
    }
    return () => {
      work.stopAll();
      for (const item of list.current) {
        revoke(item.preview);
      }
    };
  }, [latest, poll, work]);
}

interface SendersDeps {
  kind: MediaKind;
  put: PutFile;
  single: boolean;
  work: Controllers;
  setItems: SetItems;
  setUnavailable: Dispatch<SetStateAction<boolean>>;
}

/** The two kinds of work an item has: a whole upload of its file, or polling its media again. */
function useSenders({ kind, put, single, work, setItems, setUnavailable }: SendersDeps): {
  poll: (id: string, mediaId: string, waitFirst: boolean) => Promise<void>;
  upload: (id: string, file: File) => Promise<void>;
} {
  const poll = useCallback(
    async (id: string, mediaId: string, waitFirst: boolean) => {
      const signal = work.start(id);
      const settled = await pollUntilSettled(mediaId, signal, waitFirst);
      if (settled !== undefined && !signal.aborted) {
        patchItem(setItems, id, { patch: settled, single });
      }
    },
    [setItems, single, work],
  );

  const upload = useCallback(
    async (id: string, file: File) => {
      const signal = work.start(id);
      const report = (patch: ItemPatch): void => {
        if (!signal.aborted) {
          patchItem(setItems, id, { patch, single });
        }
      };
      try {
        await sendFile(file, { kind, put, signal, report });
      } catch (error) {
        // No blob store: the item goes, and the uploader says so once, calmly.
        const gone = codeOf(error) === "uploads_unavailable";
        setUnavailable((before) => before || gone);
        setItems((current) => (gone ? current.filter((item) => item.id !== id) : current));
        report(gone ? {} : { state: "failed", error: portfolioFailureMessage(error, m.media_error_send) });
      }
    },
    [kind, put, setItems, setUnavailable, single, work],
  );

  return useMemo(() => ({ poll, upload }), [poll, upload]);
}

/**
 * Uploads images of `kind` for the console: per file `createMediaUpload`, a `PUT` of the file with its
 * `uploadHeaders` (progress through `XMLHttpRequest`), `completeMediaUpload`, then `getMedia` every 1.5 s
 * until the media is ready or failed. Polling stops after two minutes and the item says it is still
 * processing; `pollAgain` looks again. Unmounting stops every upload and poll.
 */
function useUpload(kind: MediaKind, options: UploadOptions = {}): UseUpload {
  const { initial, max, put = putWithProgress, available = true } = options;
  const single = max === 1;
  const [items, setItems] = useState<readonly UploadItem[]>(() => initial ?? []);
  const [refused, setRefused] = useState(false);
  const unavailable = refused || !available;
  const work = useControllers();
  const latest = useRef(items);
  useEffect(() => {
    latest.current = items;
  }, [items]);

  const { poll, upload } = useSenders({ kind, put, single, work, setItems, setUnavailable: setRefused });

  const add = useCallback(
    (files: readonly File[]) => {
      if (!available) {
        return;
      }
      const fresh = planAdd(files, latest.current, max);
      if (fresh.length === 0) {
        return;
      }
      for (const item of displaced(latest.current, single)) {
        work.stop(item.id);
        revoke(item.preview);
      }
      // Added to the latest list, never over it: what a running upload reported stays.
      setItems((current) =>
        withAdded(
          current,
          fresh.map(({ item }) => item),
          single,
        ),
      );
      for (const { item, file } of fresh) {
        if (item.state === "uploading") {
          void upload(item.id, file);
        }
      }
    },
    [available, max, single, upload, work],
  );

  const remove = useCallback(
    (id: string) => {
      work.stop(id);
      revoke(latest.current.find((item) => item.id === id)?.preview);
      setItems((current) => current.filter((item) => item.id !== id));
    },
    [work],
  );

  const move = useCallback((id: string, toIndex: number) => {
    setItems((current) => moved(current, id, toIndex));
  }, []);

  const pollAgain = useCallback(
    (id: string) => {
      const item = latest.current.find((candidate) => candidate.id === id);
      if (item?.mediaId !== undefined && item.state === "stalled") {
        patchItem(setItems, id, { patch: { state: "processing" }, single });
        void poll(id, item.mediaId, false);
      }
    },
    [poll, single],
  );

  useResumeAndStop(latest, work, poll);

  return { items, add, remove, move, pollAgain, unavailable };
}

export type { PutFile, UploadItem, UploadOptions, UploadState, UseUpload };
export { POLL_MS, STOP_AFTER_MS } from "./uploadSteps.ts";
export { useUpload };
