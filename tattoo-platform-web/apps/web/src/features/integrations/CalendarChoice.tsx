import type { ReactElement } from "react";
import { useCallback, useId } from "react";

import { SaveBar } from "@/features/agenda/SaveBar.tsx";
import { m } from "@/paraglide/messages.js";
import { Checkbox } from "@/ui/Checkbox.tsx";

import type { CalendarInfo } from "./calendarQueries.ts";
import type { CalendarChoiceOptions } from "./useCalendarChoice.ts";
import { useCalendarChoice } from "./useCalendarChoice.ts";

interface CalendarBoxProps {
  calendar: CalendarInfo;
  isSelected: boolean;
  onToggle: (id: string, isSelected: boolean) => void;
}

function CalendarBox({ calendar: { id, name }, isSelected, onToggle }: CalendarBoxProps): ReactElement {
  const change = useCallback(
    (next: boolean) => {
      onToggle(id, next);
    },
    [id, onToggle],
  );
  return <Checkbox label={name} isSelected={isSelected} onChange={change} className="w-full wrap-anywhere" />;
}

/** The account's calendars, each with a tick when its busy times count, saved together. */
function CalendarChoice(props: CalendarChoiceOptions): ReactElement {
  const { calendars } = props;
  const hintId = useId();
  const { form, isOn } = useCalendarChoice(props);
  const { change, submit } = form;
  return (
    <form noValidate onSubmit={submit} className="flex flex-col gap-4">
      <fieldset aria-describedby={hintId} className="min-w-0">
        <legend className="text-base font-semibold">{m.calendar_choice()}</legend>
        <p id={hintId} className="pt-1 pb-2 text-sm text-muted-foreground">
          {m.calendar_choice_hint()}
        </p>
        {calendars.map((calendar) => (
          <div key={calendar.id}>
            <CalendarBox calendar={calendar} isSelected={isOn(calendar)} onToggle={change} />
          </div>
        ))}
      </fieldset>
      <SaveBar form={form} label={m.agenda_artist_save()} saved={m.calendar_choice_saved()} />
    </form>
  );
}

export { CalendarChoice };
