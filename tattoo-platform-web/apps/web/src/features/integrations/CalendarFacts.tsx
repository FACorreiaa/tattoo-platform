import { useInfiniteQuery } from "@tanstack/react-query";
import type { ReactElement } from "react";

import { timeOffPagesQuery } from "@/features/agenda/agendaQueries.ts";
import { formatInStudio } from "@/lib/studioTime.ts";
import { m } from "@/paraglide/messages.js";
import { getLocale } from "@/paraglide/runtime.js";

import type { CalendarConnection, CalendarInfo } from "./calendarQueries.ts";
import { WarningNote } from "./WarningNote.tsx";

interface FactsProps {
  studioSlug: string;
  connection: CalendarConnection;
  /** Undefined while the list is not there. */
  calendars: readonly CalendarInfo[] | undefined;
}

/** "4 de janeiro às 11:05", in the studio's zone. */
function readingText(lastReadAt: string, timeZone: string): string {
  const when = formatInStudio(lastReadAt, timeZone, getLocale(), {
    day: "numeric",
    month: "long",
    hour: "2-digit",
    minute: "2-digit",
  });
  return m.calendar_last_read({ when });
}

/** When the busy times were last read, or why they are not; nothing without the studio's zone to say it in. */
function LastRead({ studioSlug, connection, calendars }: FactsProps): ReactElement | undefined {
  // The page's own read of the agenda, only listened to here: the connection does not say the zone.
  const { data } = useInfiniteQuery({ ...timeOffPagesQuery(studioSlug), enabled: false });
  const timeZone = data?.pages[0]?.timeZone;
  const { lastReadAt } = connection;
  if (lastReadAt !== undefined) {
    return timeZone === undefined ? undefined : <p>{readingText(lastReadAt, timeZone)}</p>;
  }
  const isNoneChosen = calendars !== undefined && calendars.length > 0 && !calendars.some(({ selected }) => selected);
  return <p>{isNoneChosen ? m.calendar_none_chosen() : m.calendar_never_read()}</p>;
}

/** Whose account it is, when it was read, and what is still on its way. */
function CalendarFacts({ studioSlug, connection, calendars }: FactsProps): ReactElement {
  const { accountLabel, calendarReady, canReadBusy, canWrite } = connection;
  return (
    <div className="flex flex-col gap-1 text-base text-muted-foreground">
      <p className="wrap-anywhere text-foreground">
        {accountLabel === undefined ? m.calendar_account_unknown() : m.calendar_account({ account: accountLabel })}
      </p>
      {canReadBusy ? <LastRead studioSlug={studioSlug} connection={connection} calendars={calendars} /> : undefined}
      {canWrite && !calendarReady ? <p>{m.calendar_making()}</p> : undefined}
    </div>
  );
}

interface Unreadable {
  key: string;
  calendar: string;
  /** What the artist can do about it; undefined while the list is not there to tell. */
  hint: string | undefined;
}

/** What to do about a chosen calendar that the account does not list; an empty list has no "Guardar" below it. */
function goneHint(calendars: readonly CalendarInfo[] | undefined): string | undefined {
  if (calendars === undefined) {
    return undefined;
  }
  return calendars.length === 0 ? m.calendar_unreadable_gone_all() : m.calendar_unreadable_gone();
}

/** The chosen calendars that could not be read, by name; those without one are said once, whatever their number. */
function unreadableOf({ connection, calendars }: Omit<FactsProps, "studioSlug">): Unreadable[] {
  const named = (calendars ?? []).filter(({ id }) => connection.unreadable.includes(id));
  const known = named.map(({ id, name }) => ({
    key: id,
    calendar: m.calendar_unreadable_quoted({ name }),
    hint: m.calendar_unreadable_hint(),
  }));
  if (named.length === connection.unreadable.length) {
    return known;
  }
  return [...known, { key: "", calendar: m.calendar_unreadable_one(), hint: goneHint(calendars) }];
}

/** What the artist should know about the calendars they chose and that Google did not let be read. */
function UnreadableCalendars(props: Omit<FactsProps, "studioSlug">): ReactElement {
  return (
    <>
      {unreadableOf(props).map(({ key, calendar, hint }) => (
        <WarningNote key={key}>
          <p>{m.calendar_unreadable({ calendar })}</p>
          {hint === undefined ? undefined : <p className="text-muted-foreground">{hint}</p>}
        </WarningNote>
      ))}
    </>
  );
}

export { CalendarFacts, UnreadableCalendars };
