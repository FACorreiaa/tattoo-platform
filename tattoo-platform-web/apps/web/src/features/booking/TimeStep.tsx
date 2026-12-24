import type { ReactElement } from "react";
import { useCallback, useMemo } from "react";

import { clockTime, dayTitle } from "@/lib/studioText.ts";
import { m } from "@/paraglide/messages.js";
import { ChipGroup } from "@/ui/ChipGroup.tsx";

import type { AnswerErrors, BookingAnswers } from "./bookingAnswers.ts";
import { todayIn, zoneNote } from "./bookingText.ts";
import { FocusNote } from "./FocusNote.tsx";
import { MoreDays } from "./MoreDays.tsx";
import type { FreeTimes } from "./useFreeTimes.ts";

interface TimeStepProps {
  slug: string;
  timeZone: string;
  answers: BookingAnswers;
  errors: AnswerErrors;
  /** Why the time that was asked for was refused, when it was. */
  taken: string | undefined;
  onChange: (patch: Partial<BookingAnswers>) => void;
  times: FreeTimes;
  /** How many days with free times to show, at most. */
  shownDays: number;
  onMoreDays: () => void;
  onRetry: () => void;
}

/** The hours of one day. */
function TimeField({
  starts,
  timeZone,
  value,
  error,
  onChange,
}: {
  starts: readonly string[];
  value: string;
  error: string | undefined;
} & Pick<TimeStepProps, "onChange" | "timeZone">): ReactElement {
  const options = useMemo(
    () => starts.map((start) => ({ value: start, label: clockTime(start, timeZone) })),
    [starts, timeZone],
  );
  const change = useCallback(
    (startsAt: string) => {
      onChange({ startsAt });
    },
    [onChange],
  );
  return <ChipGroup label={m.book_time_label()} value={value} onChange={change} options={options} error={error} />;
}

/** The days with a free time, then the hours of the chosen one, all as the studio's clocks show them. */
function TimeStep(props: TimeStepProps): ReactElement {
  const { slug, timeZone, answers, errors, taken, onChange, times, shownDays, onMoreDays, onRetry } = props;
  const { days } = times;
  const today = todayIn(timeZone);
  const options = useMemo(
    () => [...days.keys()].slice(0, shownDays).map((value) => ({ value, label: dayTitle(value, today, true) })),
    [days, shownDays, today],
  );
  const change = useCallback(
    (day: string) => {
      onChange({ day, startsAt: "" });
    },
    [onChange],
  );
  const starts = days.get(answers.day);
  // The chosen day can lose its last free time: what is wrong with the hour is then said on the days.
  const error = errors.day ?? (starts === undefined ? errors.startsAt : undefined);
  const note = taken ?? (options.length === 0 ? error : undefined);
  const zone = zoneNote(timeZone);
  return (
    <>
      {zone === undefined ? undefined : <p className="text-base text-muted-foreground">{zone}</p>}
      {/* Over the days, not on them: it has the focus, and any day or hour may go when the times are read again. */}
      {note === undefined ? undefined : <FocusNote>{note}</FocusNote>}
      {options.length > 0 ? (
        <ChipGroup
          label={m.book_day_label()}
          value={starts === undefined ? "" : answers.day}
          onChange={change}
          options={options}
          error={error}
        />
      ) : undefined}
      <MoreDays
        slug={slug}
        times={times}
        timeZone={timeZone}
        shownDays={shownDays}
        onMoreDays={onMoreDays}
        onRetry={onRetry}
      />
      {starts === undefined ? undefined : (
        <TimeField
          starts={starts}
          timeZone={timeZone}
          value={answers.startsAt}
          error={errors.startsAt}
          onChange={onChange}
        />
      )}
    </>
  );
}

export { TimeStep };
