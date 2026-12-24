import { useCallback, useSyncExternalStore } from "react";

import type { Visitor } from "@/features/visitor/getVisitor.ts";

import type { IntakeAnswers } from "./answers.ts";
import type { ReferenceItem } from "./references.ts";

/** What the visitor wrote, for the confirmation. The draft itself is gone by then. */
interface Shown {
  answers: IntakeAnswers;
  /** Without their local files, which a remount lets go of. */
  references: readonly ReferenceItem[];
  client: Visitor | undefined;
}

/** The API took it (201). */
interface Confirmed {
  already: false;
  replyDays: number | undefined;
  /** Gone after a reload: the browser does not keep it. */
  shown?: Shown;
}

/** An earlier submit, whose answer was lost, or another tab's, had arrived: what is on the page may have changed since. */
interface Arrived {
  already: true;
  /** The images added after it arrived, which did not go with it. */
  missed: number;
  replyDays: number | undefined;
}

type SentIntake = Arrived | Confirmed;

const KEY_PREFIX = "tp-intake-sent:";

/**
 * What was sent, by the form's visit (`useFormPlace`), so that a change of language, which remounts the page,
 * keeps its confirmation. The tab also keeps that it was sent, for a reload, and nothing of what was in it: the
 * rest holds contact details.
 */
const sent = new Map<string, SentIntake>();
const listeners = new Set<() => void>();

/** That the visit's intake was sent, as the tab kept it before a reload. */
function recall(visit: string): SentIntake | undefined {
  try {
    const kept: unknown = JSON.parse(sessionStorage.getItem(`${KEY_PREFIX}${visit}`) ?? "0");
    if (typeof kept !== "object" || kept === null || !("already" in kept)) {
      return undefined;
    }
    const replyDays = "replyDays" in kept && typeof kept.replyDays === "number" ? kept.replyDays : undefined;
    if (kept.already === true) {
      return {
        already: true,
        missed: "missed" in kept && typeof kept.missed === "number" ? kept.missed : 0,
        replyDays,
      };
    }
    return kept.already === false ? { already: false, replyDays } : undefined;
  } catch {
    // Unreadable, or no storage.
    return undefined;
  }
}

/** What was sent in `visit`; undefined while nothing was. */
function sentIn(visit: string): SentIntake | undefined {
  const known = sent.get(visit) ?? recall(visit);
  if (known !== undefined) {
    // The same object each time: `useSyncExternalStore` compares them.
    sent.set(visit, known);
  }
  return known;
}

/** Keeps what was sent. The API's own word stands: nothing that is found out later makes it "arrived before". */
function keepSent(visit: string, intake: SentIntake): void {
  if (intake.already && sent.has(visit)) {
    return;
  }
  sent.set(visit, intake);
  try {
    sessionStorage.setItem(`${KEY_PREFIX}${visit}`, JSON.stringify({ ...intake, shown: undefined }));
  } catch {
    // No storage: a reload forgets it.
  }
  for (const listener of listeners) {
    listener();
  }
}

function subscribe(listener: () => void): () => void {
  listeners.add(listener);
  return () => {
    listeners.delete(listener);
  };
}

/** `sentIn(visit)`, as it changes. */
function useSent(visit: string): SentIntake | undefined {
  return useSyncExternalStore(
    subscribe,
    useCallback(() => sentIn(visit), [visit]),
  );
}

export type { SentIntake };
export { keepSent, sentIn, useSent };
