import type { RouterHistory } from "@tanstack/react-router";
import { useRouter } from "@tanstack/react-router";
import { useCallback, useState, useSyncExternalStore } from "react";

import type { BookingAnswers } from "./bookingAnswers.ts";
import { NO_ANSWERS } from "./bookingAnswers.ts";

/** The studio has the request: what its confirmation shows. */
interface SentBooking {
  token: string;
  expiresAt: string;
  /** The email typed; "" for none. */
  email: string;
  /** Sent as the client of the visitor's personal link, whose contacts the studio has. */
  isKnown: boolean;
}

/** How the last send went; "typing" once an answer has changed since. */
type Outcome =
  | { kind: "typing" }
  | { kind: "incomplete" }
  | { kind: "sending" }
  | { kind: "refused"; code: string }
  | { kind: "unknown" }
  | { kind: "sent"; sent: SentBooking };

interface BookingVisit {
  answers: BookingAnswers;
  /** They came by a client's personal link and are someone else. */
  isNotKnown: boolean;
  /** Their personal link stopped working while the form was open. */
  isLinkGone: boolean;
  outcome: Outcome;
  /** How many sends have come back, or were stopped for what was missing: each one moves the focus. */
  tries: number;
  /** Something was missing once: from then on each answer is judged as it is typed. */
  isChecked: boolean;
  /** The start of a request that got no answer, and may be stored; "" for none. */
  unansweredStart: string;
  /** The start the API said is taken; "" for none. The times are read again since. */
  takenStart: string;
  /** Goes up to read every free time again. */
  reads: number;
  /** How many days with free times to show, at most. */
  shownDays: number;
  /** How many periods of free times to ask for. */
  periods: number;
}

/** The days shown at first, and added by "Ver mais dias": on a phone, four rows of chips. */
const DAYS_STEP = 12;

const NEW_VISIT: BookingVisit = {
  answers: NO_ANSWERS,
  isNotKnown: false,
  isLinkGone: false,
  outcome: { kind: "typing" },
  tries: 0,
  isChecked: false,
  unansweredStart: "",
  takenStart: "",
  reads: 0,
  shownDays: DAYS_STEP,
  periods: 1,
};

/**
 * The form by its entry in the browser's history, so that a change of language, which remounts the page, keeps the
 * answers, a send on its way and, above all, the private link. Only in memory: a reload forgets it all, and neither
 * the link's token nor a contact ever reaches the browser's storage.
 */
const visits = new Map<string, BookingVisit>();
const listeners = new Set<() => void>();

function readVisit(id: string): BookingVisit {
  return visits.get(id) ?? NEW_VISIT;
}

function changeVisit(id: string, change: (visit: BookingVisit) => Partial<BookingVisit>): void {
  const visit = readVisit(id);
  visits.set(id, { ...visit, ...change(visit) });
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

function useVisit(id: string): BookingVisit {
  return useSyncExternalStore(
    subscribe,
    useCallback(() => readVisit(id), [id]),
  );
}

function entryOf({ location }: RouterHistory): string {
  const { __TSR_key: key = "" } = location.state;
  return key;
}

/**
 * The name of a visit to the form: this page's entry in the browser's history. Read once: on the way to another page
 * the history is already at that page's, with this one still on the screen.
 */
function useVisitId(slug: string, serviceId: string): string {
  const { history } = useRouter();
  // oxlint-disable-next-line react/hook-use-state -- never set again: the first entry names the visit
  const [entry] = useState(() => entryOf(history));
  return `${slug}/${serviceId}/${entry}`;
}

export type { BookingVisit, Outcome, SentBooking };
export { changeVisit, DAYS_STEP, readVisit, useVisit, useVisitId };
