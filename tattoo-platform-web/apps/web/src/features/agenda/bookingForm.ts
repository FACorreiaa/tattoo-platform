import { m } from "@/paraglide/messages.js";

import type { AgendaSettings } from "./settingsQueries.ts";
import type { Checked } from "./useDraftForm.ts";
import { within } from "./wholeNumber.ts";

// The API's limits (`internal/features/agenda/service.go`).
const MAX_NOTICE_HOURS = 336;
const MIN_HORIZON_DAYS = 7;
const MAX_HORIZON_DAYS = 90;

/** Online booking as it is typed. */
interface BookingDraft {
  isOpen: boolean;
  notice: string;
  horizon: string;
}

type BookingErrors = Partial<Record<"horizon" | "notice", string>>;

function draftOfBooking({ bookingEnabled, minNoticeHours, horizonDays }: AgendaSettings): BookingDraft {
  return { isOpen: bookingEnabled, notice: String(minNoticeHours), horizon: String(horizonDays) };
}

/** What changed since the settings were `read`, or what is wrong with it. */
function checkBooking(draft: BookingDraft, read: AgendaSettings): Checked<BookingErrors, Partial<AgendaSettings>> {
  const minNoticeHours = within(draft.notice, 0, MAX_NOTICE_HOURS);
  const horizonDays = within(draft.horizon, MIN_HORIZON_DAYS, MAX_HORIZON_DAYS);
  if (minNoticeHours === undefined || horizonDays === undefined) {
    return {
      errors: {
        ...(minNoticeHours === undefined ? { notice: m.agenda_error_notice() } : {}),
        ...(horizonDays === undefined ? { horizon: m.agenda_error_horizon() } : {}),
      },
    };
  }
  return {
    errors: {},
    input: {
      ...(draft.isOpen === read.bookingEnabled ? {} : { bookingEnabled: draft.isOpen }),
      ...(minNoticeHours === read.minNoticeHours ? {} : { minNoticeHours }),
      ...(horizonDays === read.horizonDays ? {} : { horizonDays }),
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
