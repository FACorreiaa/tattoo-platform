import { useQueryClient } from "@tanstack/react-query";

import { agendaKey } from "@/features/agenda/agendaQueries.ts";
import type { DraftForm } from "@/features/agenda/useDraftForm.ts";
import { useDraftForm } from "@/features/agenda/useDraftForm.ts";
import { codeOf } from "@/lib/apiFailure.ts";
import { m } from "@/paraglide/messages.js";

import type { CalendarConnection, CalendarInfo } from "./calendarQueries.ts";
import {
  calendarFailureMessage,
  calendarsQuery,
  connectionQuery,
  followRefusal,
  saveCalendars,
} from "./calendarQueries.ts";

/** The boxes that were touched, by the calendar's id; the others are as the list says. */
type Ticks = Readonly<Record<string, boolean>>;

interface CalendarChoiceState {
  form: DraftForm<Ticks, object, CalendarConnection>;
  isOn: (calendar: CalendarInfo) => boolean;
}

function choiceFailed(error: unknown): string {
  return codeOf(error) === "invalid_calendars"
    ? m.calendar_choice_refused()
    : calendarFailureMessage(error, () => m.agenda_save_failed());
}

/** Which calendars count, as ticked. A save sends every one that is ticked: the API replaces the whole choice. */
function useCalendarChoice(studioSlug: string, calendars: readonly CalendarInfo[]): CalendarChoiceState {
  const queryClient = useQueryClient();
  const listKey = calendarsQuery(studioSlug).queryKey;
  const form = useDraftForm<Ticks, object, string[], CalendarConnection>({
    start: {},
    check: (ticks) => ({
      errors: {},
      input: calendars.filter(({ id, selected }) => ticks[id] ?? selected).map(({ id }) => id),
    }),
    send: saveCalendars,
    refused: () => undefined,
    onSaved: (stored, sent) => {
      // Not when it was disconnected meanwhile: this answer is from before.
      queryClient.setQueryData(connectionQuery(studioSlug).queryKey, (now) =>
        now?.status === "active" ? stored : now,
      );
      queryClient.setQueryData(listKey, (listed) =>
        listed?.map((each) => ({ ...each, selected: sent[each.id] ?? each.selected })),
      );
      void queryClient.invalidateQueries({ queryKey: agendaKey(studioSlug) });
      return sent;
    },
    onFailed: (error) => {
      followRefusal(queryClient, studioSlug, error);
      if (codeOf(error) === "invalid_calendars") {
        void queryClient.invalidateQueries({ queryKey: listKey });
      }
    },
    failed: choiceFailed,
  });
  return { form, isOn: ({ id, selected }) => form.draft[id] ?? selected };
}

export { useCalendarChoice };
