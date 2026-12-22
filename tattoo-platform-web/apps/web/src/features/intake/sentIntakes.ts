import { useCallback, useSyncExternalStore } from "react";

import type { Visitor } from "@/features/visitor/getVisitor.ts";

import type { IntakeAnswers } from "./answers.ts";
import type { ReferenceItem } from "./references.ts";

/** The API took it (201): what was sent, for the confirmation. The draft itself is gone by then. */
interface Confirmed {
  already: false;
  answers: IntakeAnswers;
  /** Without their local files, which a remount lets go of. */
  references: readonly ReferenceItem[];
  client: Visitor | undefined;
  replyDays: number | undefined;
}

/** An earlier submit, whose answer was lost, had arrived: what is on the page may have changed since. */
interface Arrived {
  already: true;
  /** The images added after it arrived, which did not go with it. */
  missed: number;
  replyDays: number | undefined;
}

type SentIntake = Arrived | Confirmed;

/**
 * What was sent, by the form's visit (`useFormPlace`), so that a change of language, which remounts the page,
 * keeps its confirmation. Only in memory: it holds contact details, and a reload may forget them.
 */
const sent = new Map<string, SentIntake>();
const listeners = new Set<() => void>();

/** Keeps what was sent. The API's own word stands: nothing that is found out later makes it "arrived before". */
function keepSent(visit: string, intake: SentIntake): void {
  if (intake.already && sent.has(visit)) {
    return;
  }
  sent.set(visit, intake);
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

/** What was sent in `visit`; undefined while nothing was. */
function useSent(visit: string): SentIntake | undefined {
  return useSyncExternalStore(
    subscribe,
    useCallback(() => sent.get(visit), [visit]),
  );
}

export type { SentIntake };
export { keepSent, useSent };
