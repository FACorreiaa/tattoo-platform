import { useEffect, useMemo, useRef, useState } from "react";

import { addDays, dayInStudio } from "@/lib/studioTime.ts";

import type { SlotsQuestion } from "./bookingApi.ts";
import { getSlots } from "./bookingApi.ts";
import { todayIn } from "./bookingText.ts";
import type { BookingVisit } from "./bookingVisit.ts";

/** The most days the API reads at once. */
const PERIOD_DAYS = 31;
/** A studio takes bookings at most 90 days ahead, so three periods hold every free time there is. */
const MAX_PERIODS = 3;

/** Whose days they are, and from which on there can be any. */
interface Calendar {
  timeZone: string;
  /** The first day a guest artist can be booked on; none for the studio's own. */
  opensOn: string | undefined;
}

/** Today, or the day a guest artist arrives when that is later. */
function firstDay({ timeZone, opensOn = "" }: Calendar): string {
  const today = todayIn(timeZone);
  return opensOn > today ? opensOn : today;
}

/** What has been read, for one artist, and at which of the visit's reads. */
interface Loaded {
  artistId: string;
  reads: number;
  /** The studio's day the first period starts on. */
  from: string;
  /** The free starts of each period, in order. */
  periods: readonly (readonly string[])[];
}

interface FreeTimes {
  /** The days with a free time, in order, each with its starts. */
  days: ReadonlyMap<string, readonly string[]>;
  isLoading: boolean;
  /** The API's code when the times could not be read. */
  failure: string | undefined;
  /** The last day read; undefined before the first answer. */
  until: string | undefined;
  /** Every period there can be has been read. */
  isEverything: boolean;
  /** And none of them has a free time: there is nothing to ask for. */
  isNone: boolean;
  /** Which of the visit's reads this is. */
  reads: number;
}

function byDay(starts: readonly string[], timeZone: string): Map<string, string[]> {
  const days = new Map<string, string[]>();
  for (const start of starts) {
    const day = dayInStudio(start, timeZone);
    days.set(day, [...(days.get(day) ?? []), start]);
  }
  return days;
}

type Reading = Pick<BookingVisit, "periods" | "reads" | "takenStart">;

/** Reads the periods that are missing; the API's code when one could not be read. */
async function readPeriods(question: SlotsQuestion, kept: Loaded, wanted: number): Promise<Loaded | string> {
  const missing = Array.from({ length: wanted - kept.periods.length }, (_unused, index) => kept.periods.length + index);
  const answers = await Promise.all(
    missing.map((period) => getSlots(question, { from: addDays(kept.from, period * PERIOD_DAYS), days: PERIOD_DAYS })),
  );
  const read: (readonly string[])[] = [];
  for (const answer of answers) {
    if ("code" in answer) {
      return answer.code;
    }
    read.push(answer.slots);
  }
  return { ...kept, periods: [...kept.periods, ...read] };
}

/**
 * When the service can start with the artist, by the studio's days. A period is asked for once, and all of them again
 * when the visit's `reads` goes up; until that answer comes the old times stay, but for the one that was taken.
 */
function useFreeTimes(question: SlotsQuestion, { timeZone, opensOn }: Calendar, reading: Reading): FreeTimes {
  const { slug, serviceId, artistId } = question;
  const { periods, reads, takenStart } = reading;
  const [loaded, setLoaded] = useState<Loaded>();
  const [failure, setFailure] = useState<string>();
  const latest = useRef(loaded);
  useEffect(() => {
    latest.current = loaded;
  }, [loaded]);
  useEffect(() => {
    if (artistId === "") {
      return undefined;
    }
    let live = true;
    const have = latest.current;
    const kept =
      have?.artistId === artistId && have.reads === reads
        ? have
        : { artistId, reads, from: firstDay({ timeZone, opensOn }), periods: [] };
    const read = async (): Promise<void> => {
      setFailure(undefined);
      const answer = await readPeriods({ slug, serviceId, artistId }, kept, periods);
      if (!live) {
        return;
      }
      if (typeof answer === "string") {
        setFailure(answer);
      } else {
        setLoaded(answer);
      }
    };
    void read();
    return () => {
      live = false;
    };
  }, [artistId, opensOn, periods, reads, serviceId, slug, timeZone]);
  const own = loaded?.artistId === artistId ? loaded : undefined;
  const isStale = own !== undefined && own.reads !== reads;
  const days = useMemo(() => {
    const starts = own?.periods.flat() ?? [];
    return byDay(isStale ? starts.filter((start) => start !== takenStart) : starts, timeZone);
  }, [isStale, own, takenStart, timeZone]);
  const readCount = own?.periods.length ?? 0;
  const isEverything = readCount >= MAX_PERIODS;
  return {
    days,
    isLoading: artistId !== "" && failure === undefined && (isStale || readCount < periods),
    failure,
    until: own === undefined || readCount === 0 ? undefined : addDays(own.from, readCount * PERIOD_DAYS - 1),
    isEverything,
    isNone: isEverything && !isStale && days.size === 0,
    reads,
  };
}

export type { FreeTimes };
export { MAX_PERIODS, useFreeTimes };
