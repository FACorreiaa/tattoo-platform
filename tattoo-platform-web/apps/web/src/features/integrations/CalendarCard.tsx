import { useQuery } from "@tanstack/react-query";
import type { ReactElement } from "react";

import { AgendaFailed } from "@/features/agenda/AgendaFailed.tsx";
import { m } from "@/paraglide/messages.js";

import { CalendarNote } from "./CalendarNote.tsx";
import type { CalendarConnection } from "./calendarQueries.ts";
import { connectionQuery } from "./calendarQueries.ts";
import { CalendarState } from "./CalendarState.tsx";
import { CARD_ID } from "./cardId.ts";
import { DisconnectCalendar } from "./DisconnectCalendar.tsx";
import { useCalendarNews } from "./useCalendarNews.ts";

const NOTE_ID = "agenda-calendar-note";
const LOOK_AGAIN_MS = 5000;
/** A minute's worth: what takes longer is seen when the artist comes back to the tab. */
const MAX_LOOKS = 12;

interface LookedAt {
  state: { data: CalendarConnection | undefined; dataUpdateCount: number };
}

/** The first reading and the calendar for the sessions come seconds after connecting: looks for them, for a while. */
function lookAgain({ state: { data, dataUpdateCount } }: LookedAt): number | false {
  const isWaiting =
    data?.status === "active" &&
    ((data.canWrite && !data.calendarReady) || (data.canReadBusy && data.lastReadAt === undefined));
  return isWaiting && dataUpdateCount <= MAX_LOOKS ? LOOK_AGAIN_MS : false;
}

/**
 * The signed-in artist's own Google Calendar, on the settings page after their hours. Nothing until it is known that
 * the studio can have one: there is no heading for something that is not there.
 */
function CalendarCard({ studioSlug }: { studioSlug: string }): ReactElement | undefined {
  const { data, error, refetch } = useQuery({ ...connectionQuery(studioSlug), refetchInterval: lookAgain });
  const isShown = data === undefined ? error !== null : data.status !== "off";
  const { news, onDisconnected, headingRef } = useCalendarNews(isShown);
  if (!isShown) {
    return undefined;
  }
  // The address can be opened again later: it is connected only while the API says so.
  const said = news === "connected" && data?.status !== "active" ? undefined : news;
  return (
    <section aria-labelledby={CARD_ID} className="flex flex-col gap-6">
      <div>
        <h3
          id={CARD_ID}
          ref={headingRef}
          tabIndex={-1}
          // Words that are there with the card are read with its heading, which has the focus.
          aria-describedby={said === undefined || said === "disconnected" ? undefined : NOTE_ID}
          className="scroll-mt-4 text-xl font-semibold"
        >
          {m.calendar_title()}
        </h3>
        <CalendarNote id={NOTE_ID} news={said} />
      </div>
      {data === undefined ? (
        <AgendaFailed error={error} failed={m.calendar_failed} refetch={refetch} />
      ) : (
        <CalendarState studioSlug={studioSlug} connection={data} />
      )}
      {data === undefined || data.status === "none" ? undefined : (
        <DisconnectCalendar studioSlug={studioSlug} onDone={onDisconnected} />
      )}
    </section>
  );
}

export { CalendarCard };
