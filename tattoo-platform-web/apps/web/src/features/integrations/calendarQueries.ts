import type { QueryClient } from "@tanstack/react-query";
import { queryOptions } from "@tanstack/react-query";
import type { components } from "@tp/api-client";
import { useMemo } from "react";

import { agendaFailureMessage } from "@/features/agenda/agendaQueries.ts";
import { useActiveSession } from "@/features/session/activeSession.ts";
import { apiClient } from "@/lib/api.ts";
import { ApiFailureError, codeOf, retryOnlyFailures } from "@/lib/apiFailure.ts";
import { m } from "@/paraglide/messages.js";

type CalendarConnection = components["schemas"]["CalendarConnection"];
type CalendarInfo = components["schemas"]["CalendarInfo"];

/** What the API answers once nothing is connected. */
const NOT_CONNECTED: CalendarConnection = {
  status: "none",
  canWrite: false,
  canReadBusy: false,
  calendarReady: false,
  unreadable: [],
};

async function fetchConnection(): Promise<CalendarConnection> {
  const { data, error, response } = await apiClient.GET("/agenda/calendar");
  if (data === undefined) {
    throw new ApiFailureError("GET /agenda/calendar", response, error);
  }
  return data;
}

/**
 * The caller's own connected calendar, as it is stored: Google is not asked. The owner's and artists' alone. Kept for
 * the whole visit: who has seen their card keeps it when a later read fails. So its key says whose it is: another
 * person can sign in while this tab is open.
 */
// oxlint-disable-next-line typescript/explicit-function-return-type, typescript/explicit-module-boundary-types -- queryOptions' type carries the key's type
function connectionQuery(studioSlug: string, email: string) {
  return queryOptions({
    queryKey: ["calendar-connection", studioSlug, email],
    queryFn: fetchConnection,
    retry: retryOnlyFailures,
    gcTime: Infinity,
  });
}

/** `connectionQuery` of the signed-in user, the same object until that or the studio changes. */
function useConnectionQuery(studioSlug: string): ReturnType<typeof connectionQuery> {
  const { email } = useActiveSession().me;
  return useMemo(() => connectionQuery(studioSlug, email), [email, studioSlug]);
}

async function fetchCalendars(): Promise<CalendarInfo[]> {
  const { data, error, response } = await apiClient.GET("/agenda/calendar/calendars");
  if (data === undefined) {
    throw new ApiFailureError("GET /agenda/calendar/calendars", response, error);
  }
  return data.items;
}

/** The account's calendars. Google is asked each time, so once for each visit: a form starts from them. */
// oxlint-disable-next-line typescript/explicit-function-return-type, typescript/explicit-module-boundary-types -- as above
function calendarsQuery(studioSlug: string, email: string) {
  return queryOptions({
    queryKey: ["calendar-list", studioSlug, email],
    queryFn: fetchCalendars,
    retry: retryOnlyFailures,
    gcTime: 0,
    staleTime: Infinity,
  });
}

/** `calendarsQuery` of the signed-in user, as `useConnectionQuery`. */
function useCalendarsQuery(studioSlug: string): ReturnType<typeof calendarsQuery> {
  const { email } = useActiveSession().me;
  return useMemo(() => calendarsQuery(studioSlug, email), [email, studioSlug]);
}

/** Where to send the browser: an address good once, and for ten minutes. */
async function startConnecting(): Promise<string> {
  const { data, error, response } = await apiClient.POST("/agenda/calendar/connect");
  if (data === undefined) {
    throw new ApiFailureError("POST /agenda/calendar/connect", response, error);
  }
  return data.url;
}

/** Replaces the calendars whose busy times count. */
async function saveCalendars(busyCalendarIds: string[]): Promise<CalendarConnection> {
  const { data, error, response } = await apiClient.PATCH("/agenda/calendar", { body: { busyCalendarIds } });
  if (data === undefined) {
    throw new ApiFailureError("PATCH /agenda/calendar", response, error);
  }
  return data;
}

async function disconnectCalendar(): Promise<void> {
  const { error, response } = await apiClient.DELETE("/agenda/calendar");
  if (!response.ok) {
    throw new ApiFailureError("DELETE /agenda/calendar", response, error);
  }
}

/** The connection is not what the page shows any more: another tab, or Google, ended it. */
function isConnectionOver(error: unknown): boolean {
  return ["calendar_needs_reauth", "calendar_not_connected", "calendar_off"].includes(codeOf(error) ?? "");
}

/** After a refusal that says the connection changed, shows it as it is now. `queryKey` is the connection's. */
function followRefusal(
  queryClient: QueryClient,
  queryKey: ReturnType<typeof connectionQuery>["queryKey"],
  error: unknown,
): void {
  if (codeOf(error) === "calendar_needs_reauth") {
    // Said by the refusal itself, so not one more request that could fail.
    // Not when it was disconnected meanwhile: the refusal is from before.
    queryClient.setQueryData(queryKey, (now) =>
      now?.status === "active" ? { ...now, status: "needs_reauth" as const } : now,
    );
  } else if (isConnectionOver(error)) {
    void queryClient.invalidateQueries({ queryKey });
  }
}

/** Why a call about the calendar failed, in words. */
function calendarFailureMessage(error: unknown, fallback: () => string): string {
  return codeOf(error) === "calendar_unavailable" ? m.calendar_unavailable() : agendaFailureMessage(error, fallback);
}

export type { CalendarConnection, CalendarInfo };
export {
  calendarFailureMessage,
  disconnectCalendar,
  followRefusal,
  isConnectionOver,
  NOT_CONNECTED,
  saveCalendars,
  startConnecting,
  useCalendarsQuery,
  useConnectionQuery,
};
