import { queryOptions } from "@tanstack/react-query";
import type { components } from "@tp/api-client";

import { apiClient } from "@/lib/api.ts";
import { ApiFailureError, codeOf, retryOnlyFailures } from "@/lib/apiFailure.ts";

import type { Appointment } from "./agendaQueries.ts";
import { agendaKey } from "./agendaQueries.ts";

type AppointmentForm = components["schemas"]["AppointmentForm"];
type AppointmentInput = components["schemas"]["AppointmentInput"];
type AppointmentMove = components["schemas"]["AppointmentMove"];
type AppointmentOutcome = components["schemas"]["AppointmentOutcome"];
type AppointmentSaved = components["schemas"]["AppointmentSaved"];
type AppointmentUpdate = components["schemas"]["AppointmentUpdate"];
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

async function fetchClientForm(appointmentId: string): Promise<AppointmentForm> {
  const { data, error, response } = await apiClient.GET("/agenda/appointments/{appointmentId}/form", {
    params: { path: { appointmentId } },
  });
  if (data === undefined) {
    throw new ApiFailureError("GET /agenda/appointments/{appointmentId}/form", response, error);
  }
  return data;
}

/** What the client sent before a session; `form` is absent while there is none. */
// oxlint-disable-next-line typescript/explicit-function-return-type, typescript/explicit-module-boundary-types -- queryOptions' type carries the key's type
function clientFormQuery(studioSlug: string, appointmentId: string) {
  return queryOptions({
    queryKey: [...agendaKey(studioSlug), "session", appointmentId, "form"],
    queryFn: () => fetchClientForm(appointmentId),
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

/** Changes the note, the money or whether the deposit is paid; what is left out stays. A price is then an agreed one. */
async function updateSession(appointmentId: string, body: AppointmentUpdate): Promise<Appointment> {
  const { data, error, response } = await apiClient.PATCH("/agenda/appointments/{appointmentId}", {
    params: { path: { appointmentId } },
    body,
  });
  if (data === undefined) {
    throw new ApiFailureError("PATCH /agenda/appointments/{appointmentId}", response, error);
  }
  return data;
}

/** A new time, and maybe another artist. Its warnings never stopped it. */
async function moveSession(appointmentId: string, body: AppointmentMove): Promise<AppointmentSaved> {
  const { data, error, response } = await apiClient.POST("/agenda/appointments/{appointmentId}/move", {
    params: { path: { appointmentId } },
    body,
  });
  if (data === undefined) {
    throw new ApiFailureError("POST /agenda/appointments/{appointmentId}/move", response, error);
  }
  return data;
}

/** Calls a session off; without `notifyClient` the API decides whether the client gets a mail. */
async function cancelSession(appointmentId: string, notifyClient: boolean | undefined): Promise<Appointment> {
  const { data, error, response } = await apiClient.POST("/agenda/appointments/{appointmentId}/cancel", {
    params: { path: { appointmentId } },
    ...(notifyClient === undefined ? {} : { body: { notifyClient } }),
  });
  if (data === undefined) {
    throw new ApiFailureError("POST /agenda/appointments/{appointmentId}/cancel", response, error);
  }
  return data;
}

/** Says how a session went, or corrects what was said. */
async function saveOutcome(appointmentId: string, body: AppointmentOutcome): Promise<Appointment> {
  const { data, error, response } = await apiClient.POST("/agenda/appointments/{appointmentId}/outcome", {
    params: { path: { appointmentId } },
    body,
  });
  if (data === undefined) {
    throw new ApiFailureError("POST /agenda/appointments/{appointmentId}/outcome", response, error);
  }
  return data;
}

export type {
  AppointmentForm,
  AppointmentInput,
  AppointmentMove,
  AppointmentSaved,
  AppointmentUpdate,
  AppointmentWarning,
};
export {
  bookSession,
  cancelSession,
  clientFormQuery,
  isSessionGone,
  moveSession,
  saveOutcome,
  sessionQuery,
  updateSession,
};
