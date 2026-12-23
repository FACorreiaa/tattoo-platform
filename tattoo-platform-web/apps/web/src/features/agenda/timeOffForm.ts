import type { CalendarDate } from "@internationalized/date";

import { characterCount } from "@/features/portfolio/portfolioQueries.ts";
import { toInstant } from "@/lib/studioTime.ts";
import { m } from "@/paraglide/messages.js";
import { getLocale } from "@/paraglide/runtime.js";

import type { BusyBlock, BusyBlockInput } from "./agendaQueries.ts";
import type { Checked } from "./useDraftForm.ts";

// The API's limits (`internal/features/agenda/availability.go`).
const MAX_NOTE = 500;
/** 366 days. */
const MAX_BLOCK_MS = 31_622_400_000;

/** Time off as it is typed, in the studio's zone. */
interface TimeOffDraft {
  startDay: CalendarDate | null;
  startTime: string;
  endDay: CalendarDate | null;
  endTime: string;
  note: string;
}

type TimeOffErrors = Partial<Record<keyof TimeOffDraft, string>>;

// oxlint-disable-next-line unicorn/no-null -- DateField's "no day"
const NO_TIME_OFF: TimeOffDraft = { startDay: null, startTime: "", endDay: null, endTime: "", note: "" };

function blankErrors({ startDay, startTime, endDay, endTime }: TimeOffDraft): TimeOffErrors {
  return {
    ...(startDay === null ? { startDay: m.agenda_error_day() } : {}),
    ...(startTime === "" ? { startTime: m.agenda_error_time() } : {}),
    ...(endDay === null ? { endDay: m.agenda_error_day() } : {}),
    ...(endTime === "" ? { endTime: m.agenda_error_time() } : {}),
  };
}

/** What is wrong with the order of the two ends: on the hour when they share a day, else on the last day. */
function orderErrors(isSameDay: boolean, lengthMs: number): TimeOffErrors {
  if (lengthMs > MAX_BLOCK_MS) {
    return { endDay: m.agenda_error_time_off() };
  }
  if (lengthMs > 0) {
    return {};
  }
  return isSameDay ? { endTime: m.agenda_error_time_off_order() } : { endDay: m.agenda_error_time_off_order() };
}

function checkTimeOff(
  draft: TimeOffDraft,
  { artistId, timeZone }: { artistId: string; timeZone: string },
): Checked<TimeOffErrors, BusyBlockInput> {
  const { startDay, startTime, endDay, endTime } = draft;
  const note = draft.note.trim();
  const tooLong = characterCount(note) > MAX_NOTE ? { note: m.agenda_error_note() } : {};
  if (startDay === null || endDay === null || startTime === "" || endTime === "") {
    return { errors: { ...blankErrors(draft), ...tooLong } };
  }
  const startsAt = toInstant(startDay.toString(), startTime, timeZone);
  const endsAt = toInstant(endDay.toString(), endTime, timeZone);
  const lengthMs = Date.parse(endsAt) - Date.parse(startsAt);
  const errors = { ...orderErrors(startDay.compare(endDay) === 0, lengthMs), ...tooLong };
  return Object.keys(errors).length > 0
    ? { errors }
    : { errors, input: { artistId, startsAt, endsAt, ...(note === "" ? {} : { note }) } };
}

function timeOffErrorsOf(code: string | undefined): TimeOffErrors | undefined {
  if (code === "invalid_time") {
    return { endDay: m.agenda_error_time_off() };
  }
  return code === "invalid_note" ? { note: m.agenda_error_note() } : undefined;
}

/** From when to when in the studio's zone, with the day said once when it is the same. */
function formatBlock({ startsAt, endsAt }: BusyBlock, timeZone: string): string {
  const format = new Intl.DateTimeFormat(getLocale(), {
    day: "numeric",
    month: "short",
    hour: "2-digit",
    minute: "2-digit",
    timeZone,
  });
  return format.formatRange(new Date(startsAt), new Date(endsAt));
}

export type { TimeOffDraft, TimeOffErrors };
export { checkTimeOff, formatBlock, NO_TIME_OFF, timeOffErrorsOf };
