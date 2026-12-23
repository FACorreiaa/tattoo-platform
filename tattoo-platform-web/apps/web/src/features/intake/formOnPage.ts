import { useCallback, useEffect, useSyncExternalStore } from "react";

import type { SendDeps, SendOutcome } from "./sendIntake.ts";
import type { IntakeDraftStore } from "./useIntakeDraft.ts";

/** The form as it is on the page now. */
interface FormOnPage {
  /** What it works with: another one has its own copy of the draft and the rules. */
  deps: SendDeps;
  /** Tells the visitor that the request was not sent, and why. */
  refused: (outcome: Exclude<SendOutcome, { kind: "sent" }>) => void;
}

/**
 * The form on the page, by its visit (`useFormPlace`). A change of language puts another in the place of the one
 * that sent the request, and the answer has to be told by the one the visitor sees.
 */
const forms = new Map<string, FormOnPage>();
const waiting = new Map<string, ((form: FormOnPage) => void)[]>();
/** The visits with a send on its way, whichever form started it: a second one would be a second lead. */
const sending = new Set<string>();
/** The session start on its way in each visit, whichever form asked for it: a second one would be a second session. */
const starting = new Map<string, Promise<string>>();
const listeners = new Set<() => void>();

/** Makes `form` the one on the page in `visit`, for as long as it is there. */
function useOnPage(visit: string, form: FormOnPage): void {
  // On every render, so that it is never an earlier one's.
  useEffect(() => {
    forms.set(visit, form);
    for (const tell of waiting.get(visit) ?? []) {
      tell(form);
    }
    waiting.delete(visit);
    return () => {
      forms.delete(visit);
    };
  });
}

/**
 * The draft to write to for a request made in `visit`: the one of the form on the page, which `own` is no longer
 * after a change of language. While there is none it is `own`, whose copy in the browser the next form opens with.
 */
function draftOnPage(visit: string, own: IntakeDraftStore): IntakeDraftStore {
  return forms.get(visit)?.deps.draft ?? own;
}

/** The form on the page in `visit`, or the next one there: it is still opening, or the visitor left and may return. */
function nextForm(visit: string): Promise<FormOnPage> {
  const form = forms.get(visit);
  if (form !== undefined) {
    return Promise.resolve(form);
  }
  // oxlint-disable-next-line promise/avoid-new -- settled by the form that comes next
  return new Promise((resolve) => {
    waiting.set(visit, [...(waiting.get(visit) ?? []), resolve]);
  });
}

/** Runs `start`, which is on its way in `visit` until it is settled. */
async function startIn(visit: string, start: () => Promise<string>): Promise<string> {
  try {
    return await start();
  } finally {
    starting.delete(visit);
  }
}

/** The token of the session `start` starts, or of the start on its way in `visit`: images are added several at a time. */
function sharedStart(visit: string, start: () => Promise<string>): Promise<string> {
  const started = starting.get(visit) ?? startIn(visit, start);
  starting.set(visit, started);
  return started;
}

function tellAll(): void {
  for (const listener of listeners) {
    listener();
  }
}

/** Starts a send in `visit`; false when one is on its way already. */
function beginSend(visit: string): boolean {
  if (sending.has(visit)) {
    return false;
  }
  sending.add(visit);
  tellAll();
  return true;
}

function endSend(visit: string): void {
  sending.delete(visit);
  tellAll();
}

function subscribe(listener: () => void): () => void {
  listeners.add(listener);
  return () => {
    listeners.delete(listener);
  };
}

/** Whether a send is on its way in `visit`. */
function useIsSending(visit: string): boolean {
  return useSyncExternalStore(
    subscribe,
    useCallback(() => sending.has(visit), [visit]),
  );
}

export type { FormOnPage };
export { beginSend, draftOnPage, endSend, nextForm, sharedStart, useIsSending, useOnPage };
