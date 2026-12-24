import type { ReactElement } from "react";

import { agendaFailureMessage } from "@/features/agenda/agendaQueries.ts";
import { m } from "@/paraglide/messages.js";

import { CalendarHeading } from "./CalendarHeading.tsx";
import { CalendarState } from "./CalendarState.tsx";
import { CARD_ID } from "./cardId.ts";
import { DisconnectCalendar } from "./DisconnectCalendar.tsx";
import { ReadFailed } from "./ReadFailed.tsx";
import { useCalendarNews, useGoToCard } from "./useCalendarNews.ts";
import { useConnection } from "./useConnection.ts";

/**
 * The signed-in artist's own Google Calendar, on the settings page after their hours. Nothing until it is known that
 * the studio can have one: there is no heading for something that is not there. A read that fails before that is said
 * only to an artist who came for the card (ruling R86); once the card was there it stays, with what it last knew.
 */
function CalendarCard({ studioSlug }: { studioSlug: string }): ReactElement | undefined {
  const { data, lastError, hasFailed, refetch } = useConnection(studioSlug);
  const { news, isAwaited, onDisconnected } = useCalendarNews();
  const isShown = data === undefined ? isAwaited && hasFailed : data.status !== "off";
  useGoToCard(isShown && isAwaited ? (news ?? "link") : undefined);
  if (!isShown) {
    return undefined;
  }
  // The address can be opened again later: it is connected only while the API says so.
  const said = news === "connected" && data?.status !== "active" ? undefined : news;
  return (
    <section aria-labelledby={CARD_ID} className="flex flex-col gap-6">
      <CalendarHeading said={said} />
      {data === undefined ? (
        <ReadFailed error={lastError} why={agendaFailureMessage(lastError, m.calendar_failed)} ask={refetch} />
      ) : (
        <CalendarState studioSlug={studioSlug} connection={data} isNew={said === "connected"} />
      )}
      {data === undefined || data.status === "none" ? undefined : (
        <DisconnectCalendar studioSlug={studioSlug} onDone={onDisconnected} />
      )}
    </section>
  );
}

export { CalendarCard };
