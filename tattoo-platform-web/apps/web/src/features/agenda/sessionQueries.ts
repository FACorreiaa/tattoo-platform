import { queryOptions } from "@tanstack/react-query";
import type { components } from "@tp/api-client";

import { apiClient } from "@/lib/api.ts";
import { ApiFailureError, codeOf, retryOnlyFailures } from "@/lib/apiFailure.ts";

import type { Appointment } from "./agendaQueries.ts";
import { agendaKey } from "./agendaQueries.ts";

type AppointmentInput = components["schemas"]["AppointmentInput"];
type AppointmentSaved = components["schemas"]["AppointmentSaved"];
type AppointmentWarning = components["schemas"]["AppointmentWarning"];

async function fetchSession(appointmentId: string): Promise<Appointment> {
  const { data, error, response } = await apiClient.GET("/agenda/appointments/{appointmentId}", {
    params: { path: { appointmentId } },
  });
  if (data === undefined) {
    throw new ApiFailureError("GET /agenda/appointments/{appointmentId}", response, error);
  }
  return data;
}

/** One session, whatever its status. Only this answer has the WhatsApp link. */
// oxlint-disable-next-line typescript/explicit-function-return-type, typescript/explicit-module-boundary-types -- queryOptions' type carries the key's type
function sessionQuery(studioSlug: string, appointmentId: string) {
  return queryOptions({
    queryKey: [...agendaKey(studioSlug), "session", appointmentId],
    queryFn: () => fetchSession(appointmentId),
    retry: retryOnlyFailures,
  });
}

/** No such session in this studio; an address that is not an id gets `invalid_request`. */
function isSessionGone(error: unknown): boolean {
  const code = codeOf(error);
  return code === "appointment_not_found" || code === "invalid_request";
}

/** Books a session. Its warnings never stopped it. */
async function bookSession(input: AppointmentInput): Promise<AppointmentSaved> {
  const { data, error, response } = await apiClient.POST("/agenda/appointments", { body: input });
  if (data === undefined) {
    throw new ApiFailureError("POST /agenda/appointments", response, error);
  }
  return data;
}

export type { AppointmentInput, AppointmentSaved, AppointmentWarning };
export { bookSession, isSessionGone, sessionQuery };
