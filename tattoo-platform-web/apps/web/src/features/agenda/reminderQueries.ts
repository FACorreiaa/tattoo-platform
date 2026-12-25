import { queryOptions } from "@tanstack/react-query";
import type { components } from "@tp/api-client";

import { apiClient } from "@/lib/api.ts";
import { ApiFailureError, codeOf, retryOnlyFailures } from "@/lib/apiFailure.ts";

import type { AppointmentMessage } from "./clientNews.ts";

type Reminder = components["schemas"]["Reminder"];
type ReminderQueueRead = components["schemas"]["ReminderQueue"];
/** What staff did with a reminder: sent it, or left it out. */
type ReminderMark = components["schemas"]["ReminderMark"]["state"];

/** The refusals of a reminder that somebody else handled, or whose session went or moved. */
const OVER: ReadonlySet<string | undefined> = new Set(["reminder_not_found", "invalid_transition"]);

/** Whether the API says that this reminder is not to be sent any more. */
function isReminderOver(error: unknown): boolean {
  return OVER.has(codeOf(error));
}

async function fetchReminders(): Promise<ReminderQueueRead> {
  const { data, error, response } = await apiClient.GET("/agenda/reminders");
  if (data === undefined) {
    throw new ApiFailureError("GET /agenda/reminders", response, error);
  }
  return data;
}

/**
 * What is to be sent by hand, read once each time the queue is opened and never while it is open: a card must not
 * change under whoever is sending it. So not under `agendaKey`, which every change of a session reads again.
 */
// oxlint-disable-next-line typescript/explicit-function-return-type, typescript/explicit-module-boundary-types -- queryOptions' type carries the key's type
function remindersQuery(studioSlug: string) {
  return queryOptions({
    queryKey: ["agenda-reminders", studioSlug],
    queryFn: fetchReminders,
    retry: retryOnlyFailures,
    gcTime: 0,
    staleTime: Infinity,
  });
}

/** The message to send. Every call mints a private link, so ask only when someone wants it. */
async function openReminder(reminderId: string): Promise<AppointmentMessage> {
  const { data, error, response } = await apiClient.POST("/agenda/reminders/{reminderId}/message", {
    params: { path: { reminderId } },
  });
  if (data === undefined) {
    throw new ApiFailureError("POST /agenda/reminders/{reminderId}/message", response, error);
  }
  return data;
}

async function markReminder(reminderId: string, state: ReminderMark): Promise<void> {
  const { error, response } = await apiClient.PUT("/agenda/reminders/{reminderId}", {
    params: { path: { reminderId } },
    body: { state },
  });
  if (!response.ok) {
    throw new ApiFailureError("PUT /agenda/reminders/{reminderId}", response, error);
  }
}

export type { Reminder, ReminderMark, ReminderQueueRead };
export { isReminderOver, markReminder, openReminder, remindersQuery };
