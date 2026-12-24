import type { components } from "@tp/api-client";

import { apiClient } from "@/lib/api.ts";
import { ApiFailureError } from "@/lib/apiFailure.ts";

import type { Appointment } from "./agendaQueries.ts";

type AppointmentMessage = components["schemas"]["AppointmentMessage"];
type MessageKind = components["schemas"]["AppointmentMessageKind"];

/** How a client hears what the studio did: by mail, by a message staff send, or only the API can tell which. */
type Reach = "hand" | "mail" | "unknown";

/** What to tell a client by hand. */
interface News {
  appointmentId: string;
  kind: MessageKind;
  /** The session's when this was the news. Once it has a later one, there is something else to tell. */
  revision: number;
}

function reachOf({ contactByHand }: Pick<Appointment, "contactByHand">): Reach {
  return contactByHand ? "hand" : "mail";
}

/** Staff choose whether a mail goes, where one may. */
function canChooseMail(reach: Reach | undefined): boolean {
  return reach === "mail" || reach === "unknown";
}

/** Whether `startsAt` is still to come: what is past is no news, and the API mails nobody about it. */
function isAhead(startsAt: string): boolean {
  return Date.parse(startsAt) > Date.now();
}

/**
 * The `notifyClient` to send: what staff chose, or no for a session in the past. Left out for whoever is told by hand:
 * no mail can go.
 */
function mailChoice(reach: Reach | undefined, isPast: boolean, isTold: boolean): { notifyClient?: boolean } {
  return reach === "hand" ? {} : { notifyClient: !isPast && isTold };
}

/** The message that staff have to send about what they did, when no mail can. */
function newsByHand({ id, contactByHand, startsAt, revision }: Appointment, kind: MessageKind): News | undefined {
  return contactByHand && isAhead(startsAt) ? { appointmentId: id, kind, revision } : undefined;
}

/** What to send the client by hand. Every call mints a private link, so ask only when someone wants it. */
async function openAppointmentMessage({ appointmentId, kind }: News): Promise<AppointmentMessage> {
  const { data, error, response } = await apiClient.POST("/agenda/appointments/{appointmentId}/message", {
    params: { path: { appointmentId } },
    body: { kind },
  });
  if (data === undefined) {
    throw new ApiFailureError("POST /agenda/appointments/{appointmentId}/message", response, error);
  }
  return data;
}

export type { AppointmentMessage, MessageKind, News, Reach };
export { canChooseMail, isAhead, mailChoice, newsByHand, openAppointmentMessage, reachOf };
