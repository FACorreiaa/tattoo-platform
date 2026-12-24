import type { components } from "@tp/api-client";

import { apiClient } from "@/lib/api.ts";
import { ApiFailureError } from "@/lib/apiFailure.ts";

import type { Appointment } from "./agendaQueries.ts";

type BookingConfirmed = components["schemas"]["BookingConfirmed"];
type BookingDecline = components["schemas"]["BookingDecline"];

/** Makes a request a session, and its visitor a client, unless they are one. A client with an email gets one. */
async function confirmRequest(appointmentId: string): Promise<BookingConfirmed> {
  const { data, error, response } = await apiClient.POST("/agenda/appointments/{appointmentId}/confirm", {
    params: { path: { appointmentId } },
  });
  if (data === undefined) {
    throw new ApiFailureError("POST /agenda/appointments/{appointmentId}/confirm", response, error);
  }
  return data;
}

/** Turns a request down, with a message to the client when there is one. */
async function declineRequest(appointmentId: string, body: BookingDecline): Promise<Appointment> {
  const { data, error, response } = await apiClient.POST("/agenda/appointments/{appointmentId}/decline", {
    params: { path: { appointmentId } },
    body,
  });
  if (data === undefined) {
    throw new ApiFailureError("POST /agenda/appointments/{appointmentId}/decline", response, error);
  }
  return data;
}

export type { BookingConfirmed, BookingDecline };
export { confirmRequest, declineRequest };
