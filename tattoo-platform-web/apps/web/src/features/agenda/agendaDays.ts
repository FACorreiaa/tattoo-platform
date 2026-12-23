import { queryOptions } from "@tanstack/react-query";

import { codeOf, retryOnlyFailures } from "@/lib/apiFailure.ts";
import { dayInStudio, toInstant } from "@/lib/studioTime.ts";

import type { Agenda } from "./agendaQueries.ts";
import { agendaKey, fetchAgenda } from "./agendaQueries.ts";

const DAYS_IN_WEEK = 7;
const DAY_MS = 86_400_000;
/** `Date` counts the days of the week from Sunday; this many more, and the count starts on Monday. */
const FROM_MONDAY = 6;

/** The day `count` days after `day`, or before it; both are `2027-03-28`. */
function addDays(day: string, count: number): string {
  // In UTC every day is as long as the next.
  return dayInStudio(new Date(Date.parse(day) + count * DAY_MS).toISOString(), "UTC");
}

/** The Monday of the week `day` is in. */
function mondayOf(day: string): string {
  const weekday = new Date(`${day}T00:00:00Z`).getUTCDay();
  return addDays(day, -((weekday + FROM_MONDAY) % DAYS_IN_WEEK));
}

/** The agenda of some whole days in the studio. */
interface AgendaDays extends Agenda {
  /** The day it is in the studio. */
  today: string;
  /** The days asked for, in order. */
  days: readonly string[];
}

/** Which days to ask for, given the day it is in the studio. */
type Span = (today: string) => readonly string[];

/** The week `day` is in, Monday first; without a day, the present one. */
function weekFrom(day: string | undefined): Span {
  return (today) => {
    const monday = mondayOf(day ?? today);
    return Array.from({ length: DAYS_IN_WEEK }, (_unused, index) => addDays(monday, index));
  };
}

function oneDay(today: string): readonly string[] {
  return [today];
}

/** The browser's zone: nearly always the studio's, which only the API's answer says. */
function browserZone(): string {
  return new Intl.DateTimeFormat().resolvedOptions().timeZone;
}

/** The day it is on the device: nearly always the studio's too. */
function browserToday(): string {
  return dayInStudio(new Date().toISOString(), browserZone());
}

interface Range {
  today: string;
  days: readonly string[];
  from: string;
  to: string;
}

/** The days of `span` when the studio is in `zone`: from the first one's midnight to the one after the last. */
function rangeIn(span: Span, zone: string): Range {
  const today = dayInStudio(new Date().toISOString(), zone);
  const days = span(today);
  const from = toInstant(days[0] ?? today, "00:00", zone);
  return { today, days, from, to: toInstant(addDays(days.at(-1) ?? today, 1), "00:00", zone) };
}

/** Of `artistId`, or of everyone when that person is not one of the studio's artists any more. */
async function fetchRange({ from, to }: Range, artistId: string | undefined): Promise<Agenda> {
  try {
    return await fetchAgenda({ from, to, ...(artistId === undefined ? {} : { artistId }) });
  } catch (error) {
    if (artistId === undefined || codeOf(error) !== "artist_not_found") {
      throw error;
    }
    return fetchAgenda({ from, to });
  }
}

/**
 * The agenda of whole days in the studio. Only the answer says which zone the studio is in, so the first request
 * takes the browser's, nearly always the same one; when its days are not the studio's, they are asked for again.
 */
async function fetchDays(span: Span, artistId?: string): Promise<AgendaDays> {
  const guess = rangeIn(span, browserZone());
  const first = await fetchRange(guess, artistId);
  const { from, to, today, days } = rangeIn(span, first.timeZone);
  const agenda = from === guess.from && to === guess.to ? first : await fetchRange({ from, to, today, days }, artistId);
  return { ...agenda, today, days };
}

/** The week `day` is in, or the present one, of one artist or of everyone. */
// oxlint-disable-next-line typescript/explicit-function-return-type, typescript/explicit-module-boundary-types -- queryOptions' type carries the key's type
function weekQuery(studioSlug: string, day: string | undefined, artistId: string | undefined) {
  return queryOptions({
    queryKey: [...agendaKey(studioSlug), "week", day === undefined ? "present" : mondayOf(day), artistId ?? "everyone"],
    queryFn: () => fetchDays(weekFrom(day), artistId),
    retry: retryOnlyFailures,
  });
}

/** Today in the studio, of everyone. */
// oxlint-disable-next-line typescript/explicit-function-return-type, typescript/explicit-module-boundary-types -- as above
function todayQuery(studioSlug: string) {
  return queryOptions({
    queryKey: [...agendaKey(studioSlug), "today"],
    queryFn: () => fetchDays(oneDay),
    retry: retryOnlyFailures,
  });
}

export type { AgendaDays };
export { addDays, browserToday, DAYS_IN_WEEK, fetchDays, mondayOf, oneDay, todayQuery, weekFrom, weekQuery };
