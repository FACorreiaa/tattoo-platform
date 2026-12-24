import { codeOf, isRefusal } from "@/lib/apiFailure.ts";
import { m } from "@/paraglide/messages.js";

import type { Appointment } from "./agendaQueries.ts";
import { agendaFailureMessage } from "./agendaQueries.ts";
import type { Zone } from "./answerNotes.ts";
import { confirmedNote, declinedNote } from "./answerNotes.ts";
import type { MessageKind } from "./clientNews.ts";
import { newsByHand } from "./clientNews.ts";
import { crossedText, overtakenText } from "./requestText.ts";
import { isSessionGone } from "./sessionQueries.ts";
import type { Fate } from "./useSaid.ts";

/** The answer that staff gave, and that failed. */
interface Pressed {
  status: "confirmed" | "declined";
  /** What they wrote to the client with a no; "" for nothing. */
  message?: string;
}

/** The message that tells a client of a request that ended so. Who cancelled is not known, so there is none for it. */
const KINDS: Readonly<Partial<Record<Appointment["status"], MessageKind>>> = {
  confirmed: "confirmed",
  declined: "declined",
  expired: "expired",
};

/** Why an answer came too late; `now` is the request as it was read since, undefined when it could not be. */
function overtakenNote(now: Appointment | undefined): Fate {
  const kind = now === undefined ? undefined : KINDS[now.status];
  return {
    text: overtakenText(now?.status),
    isError: true,
    // Whoever answered first may have lost the answer to that, and never seen that there is a message to send.
    news: now === undefined || kind === undefined ? undefined : newsByHand(now, kind),
  };
}

/** How a request stands after an answer whose own answer was lost; undefined while it still waits for one. */
function standingNote(now: Appointment | undefined, { status }: Pressed, zone: Zone): Fate | undefined {
  if (now === undefined || now.status === "requested") {
    return undefined;
  }
  if (now.status !== status) {
    return { ...overtakenNote(now), text: crossedText(now.status) };
  }
  return status === "confirmed" ? confirmedNote({ appointment: now, client: now.client }, zone) : declinedNote(now);
}

/** The message that went with an answer that did not count, given back; `now` is the request as it was read since. */
function unsentOf({ message = "" }: Pressed, now: Appointment | undefined): Fate["unsent"] {
  if (message === "") {
    return undefined;
  }
  // Declined, it may be by an earlier try of staff's own, whose answer was lost: then the message went with that.
  const isOther = now !== undefined && now.status !== "declined" && now.status !== "requested";
  return { lead: isOther ? m.request_message_unsent() : m.request_message_unsure(), text: message };
}

interface Reading {
  pressed: Pressed;
  /** The request as the API has it now; undefined when it cannot be read. */
  read: () => Promise<Appointment | undefined>;
  zone: Zone;
}

/**
 * What became of a request that could not be answered, when it no longer waits for an answer. Undefined when it
 * does, as far as can be told: then the failure itself is what there is to say.
 */
async function fateAfter(error: unknown, { pressed, read, zone }: Reading): Promise<Fate | undefined> {
  const isOver = codeOf(error) === "invalid_transition";
  const isGone = isSessionGone(error);
  if (isRefusal(error) && !isOver && !isGone) {
    return undefined;
  }
  const now = await read();
  const unsent = unsentOf(pressed, now);
  if (isGone) {
    return { text: agendaFailureMessage(error, m.request_answer_failed), isError: true, unsent };
  }
  const fate = isOver ? overtakenNote(now) : standingNote(now, pressed, zone);
  return fate?.isError === true ? { ...fate, unsent } : fate;
}

export type { Pressed };
export { fateAfter };
