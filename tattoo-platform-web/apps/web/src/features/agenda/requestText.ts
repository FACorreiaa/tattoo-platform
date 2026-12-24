import { atHandle } from "@/features/clients/clientQueries.ts";
import { formatDuration } from "@/lib/studioText.ts";
import { m } from "@/paraglide/messages.js";

import type { Appointment } from "./agendaQueries.ts";

/** The time left to answer, in words: "5 h 20 min". Undefined at 0: this device's clock may be wrong about that. */
function timeLeftText(minutes: number | undefined): string | undefined {
  if (minutes === undefined || minutes === 0) {
    return undefined;
  }
  return minutes <= 1 ? m.request_time_under_minute() : formatDuration(minutes);
}

/** Why a request could not be answered, by how it stands now; undefined when that could not be read. */
function overtakenText(status: Appointment["status"] | undefined): string {
  // Still a request, says a read that must have been older than the refusal.
  if (status === undefined || status === "requested") {
    return m.request_was_closed();
  }
  if (status === "expired") {
    return m.request_was_expired();
  }
  return status === "cancelled" ? m.request_was_cancelled() : m.request_was_answered();
}

/** The same for an answer that was lost, where someone at the studio gave the other one. */
function crossedText(status: Appointment["status"]): string {
  if (status === "confirmed") {
    return m.request_crossed_confirmed();
  }
  return status === "declined" ? m.request_crossed_declined() : overtakenText(status);
}

/** Why a request was not there to be answered, or a session to be changed; `now` is it as it was read since. */
function outdatedText(before: Appointment["status"], now: Appointment | undefined): string {
  if (before === "requested") {
    return overtakenText(now?.status);
  }
  return now === undefined ? m.session_changed_reload() : m.session_changed_elsewhere();
}

/** How to reach whoever asked, as they typed it; undefined for a client who has only their record. */
function contactText({ contact }: Pick<Appointment, "contact">): string | undefined {
  const { phone, email, instagram } = contact ?? {};
  const ways = [phone, email, instagram === undefined ? undefined : atHandle(instagram)];
  return ways.filter((way) => way !== undefined).join(" · ") || undefined;
}

/** The id of the button in a request's row that opens the dialog, which gives focus back to it. */
function declineButtonId(requestId: string): string {
  return `request-${requestId}-decline`;
}

export { contactText, crossedText, declineButtonId, outdatedText, overtakenText, timeLeftText };
