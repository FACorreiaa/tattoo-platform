import type { CalendarDate } from "@internationalized/date";
import type { ReactElement } from "react";
import { useCallback, useMemo } from "react";

import { m } from "@/paraglide/messages.js";
import { DateField } from "@/ui/DateField.tsx";
import { Select } from "@/ui/Select.tsx";
import { TimeField } from "@/ui/TimeField.tsx";

import type { AgendaArtist } from "./agendaQueries.ts";
import { artistLabel } from "./artistForm.ts";
import { durationOptions } from "./serviceForm.ts";
import type { TimeDraft, TimeErrors } from "./sessionTime.ts";
import { jumpNote } from "./sessionTime.ts";

interface TimeFieldsProps {
  draft: TimeDraft;
  patch: (fields: Partial<TimeDraft>) => void;
  errors: TimeErrors;
  timeZone: string;
  artists: readonly AgendaArtist[];
  /** Whose it is already: they may have left since, and are then a choice of their own. */
  current?: string | undefined;
}

/** Whose session it is, when there is a choice, then its day, hour and length in the studio's zone. */
function TimeFields({ draft, patch, errors, timeZone, artists, current }: TimeFieldsProps): ReactElement {
  const setArtist = useCallback(
    (artist: string) => {
      patch({ artist });
    },
    [patch],
  );
  const setDay = useCallback(
    (day: CalendarDate | null) => {
      patch({ day });
    },
    [patch],
  );
  const setTime = useCallback(
    (time: string) => {
      patch({ time });
    },
    [patch],
  );
  const setDuration = useCallback(
    (duration: string) => {
      patch({ duration });
    },
    [patch],
  );
  const durations = useMemo(() => durationOptions(), []);
  const options = useMemo(() => {
    const here = artists.map((artist) => ({ value: artist.userId, label: artistLabel(artist) }));
    return current === undefined || here.some(({ value }) => value === current)
      ? here
      : [{ value: current, label: m.agenda_artist_gone() }, ...here];
  }, [artists, current]);
  return (
    <>
      {options.length > 1 ? (
        <Select
          label={m.agenda_artist()}
          value={draft.artist}
          onChange={setArtist}
          options={options}
          error={errors.artist}
        />
      ) : undefined}
      <div className="grid gap-6 sm:grid-cols-2">
        <DateField label={m.session_day()} value={draft.day} onChange={setDay} error={errors.day} />
        <TimeField
          label={m.session_time()}
          value={draft.time}
          onChange={setTime}
          error={errors.time}
          description={jumpNote(draft, timeZone)}
        />
      </div>
      <Select
        label={m.services_duration_label()}
        value={draft.duration}
        onChange={setDuration}
        options={durations}
        error={errors.duration}
      />
    </>
  );
}

export { TimeFields };
