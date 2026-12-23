import { m } from "@/paraglide/messages.js";

import type { AgendaSettings } from "./agendaQueries.ts";
import type { Checked } from "./useDraftForm.ts";

// The API's limits (`internal/features/agenda/service.go`).
const MAX_NOTICE_HOURS = 336;
const MIN_HORIZON_DAYS = 7;
const MAX_HORIZON_DAYS = 90;
const WHOLE_NUMBER = /^\d{1,3}$/u;

/** The limits of online booking as they are typed. */
interface BookingDraft {
  notice: string;
  horizon: string;
}

type BookingErrors = Partial<Record<keyof BookingDraft, string>>;

function draftOfBooking({ minNoticeHours, horizonDays }: AgendaSettings): BookingDraft {
  return { notice: String(minNoticeHours), horizon: String(horizonDays) };
}

/** The whole number typed, or undefined when it is not one from `min` to `max`. */
function within(text: string, min: number, max: number): number | undefined {
  const trimmed = text.trim();
  const value = WHOLE_NUMBER.test(trimmed) ? Number(trimmed) : Number.NaN;
  return value >= min && value <= max ? value : undefined;
}

/** The API replaces every setting, so the ones without a field go back as they were `loaded`. */
function checkBooking(draft: BookingDraft, loaded: AgendaSettings): Checked<BookingErrors, AgendaSettings> {
  const minNoticeHours = within(draft.notice, 0, MAX_NOTICE_HOURS);
  const horizonDays = within(draft.horizon, MIN_HORIZON_DAYS, MAX_HORIZON_DAYS);
  if (minNoticeHours !== undefined && horizonDays !== undefined) {
    return { errors: {}, input: { ...loaded, minNoticeHours, horizonDays } };
  }
  return {
    errors: {
      ...(minNoticeHours === undefined ? { notice: m.agenda_error_notice() } : {}),
      ...(horizonDays === undefined ? { horizon: m.agenda_error_horizon() } : {}),
    },
  };
}

function bookingErrorsOf(code: string | undefined): BookingErrors | undefined {
  if (code === "invalid_min_notice") {
    return { notice: m.agenda_error_notice() };
  }
  return code === "invalid_horizon" ? { horizon: m.agenda_error_horizon() } : undefined;
}

export type { BookingDraft, BookingErrors };
export { bookingErrorsOf, checkBooking, draftOfBooking };
