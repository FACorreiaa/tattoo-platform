import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import type { SubmitEvent, ReactElement } from "react";
import { useCallback, useMemo, useState } from "react";

import { agendaKey } from "@/features/agenda/agendaQueries.ts";
import { isStudioSwitch } from "@/lib/apiFailure.ts";
import { m } from "@/paraglide/messages.js";
import { Button } from "@/ui/Button.tsx";
import { ErrorNote } from "@/ui/ErrorNote.tsx";
import { Select } from "@/ui/Select.tsx";
import { TextField } from "@/ui/TextField.tsx";

import type { StudioSettings } from "./guestQueries.ts";
import { guestFailureMessage, saveSettings, settingsQuery, spotsKey, TIME_ZONES } from "./guestQueries.ts";

const MAX_DAYS = 60;
const WHOLE_NUMBER = /^\d{1,2}$/u;

/** A count of days the API takes: a whole number from 0 to 60. */
function days(text: string): number | undefined {
  const trimmed = text.trim();
  const value = WHOLE_NUMBER.test(trimmed) ? Number(trimmed) : Number.NaN;
  return value >= 0 && value <= MAX_DAYS ? value : undefined;
}

function useSaveWindow(studioSlug: string): ReturnType<typeof useMutation<StudioSettings, Error, StudioSettings>> {
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: saveSettings,
    onSuccess: async (saved) => {
      queryClient.setQueryData(settingsQuery(studioSlug).queryKey, saved);
      // A spot's `access` depends on the window and the time zone: the API works the groups out again. The
      // agenda's days, today among them, are those of the time zone.
      await Promise.all([
        queryClient.invalidateQueries({ queryKey: spotsKey(studioSlug) }),
        queryClient.invalidateQueries({ queryKey: agendaKey(studioSlug) }),
      ]);
    },
  });
}

function WindowForm({ studioSlug, settings }: { studioSlug: string; settings: StudioSettings }): ReactElement {
  const [before, setBefore] = useState(String(settings.guestAccessDaysBefore));
  const [after, setAfter] = useState(String(settings.guestAccessDaysAfter));
  const [timeZone, setTimeZone] = useState(settings.timeZone);
  const [checked, setChecked] = useState(false);
  const { mutate, isPending, isSuccess, error, reset } = useSaveWindow(studioSlug);
  const zones = useMemo(() => TIME_ZONES.map(({ value, label }) => ({ value, label: label() })), []);
  const submit = useCallback(
    (event: SubmitEvent<HTMLFormElement>) => {
      event.preventDefault();
      setChecked(true);
      reset();
      const daysBefore = days(before);
      const daysAfter = days(after);
      if (daysBefore !== undefined && daysAfter !== undefined) {
        mutate({ guestAccessDaysBefore: daysBefore, guestAccessDaysAfter: daysAfter, timeZone });
      }
    },
    [after, before, mutate, reset, timeZone],
  );
  const invalid = (text: string): string | undefined =>
    checked && days(text) === undefined ? m.window_days_invalid() : undefined;
  return (
    <form noValidate onSubmit={submit} className="flex max-w-(--container-prose) flex-col gap-6">
      <div className="grid gap-6 sm:grid-cols-2">
        <TextField
          label={m.window_before_label()}
          inputMode="numeric"
          value={before}
          onChange={setBefore}
          error={invalid(before)}
        />
        <TextField
          label={m.window_after_label()}
          inputMode="numeric"
          value={after}
          onChange={setAfter}
          error={invalid(after)}
        />
      </div>
      <Select label={m.window_time_zone_label()} value={timeZone} onChange={setTimeZone} options={zones} />
      {error === null || isStudioSwitch(error) ? undefined : (
        <ErrorNote>{guestFailureMessage(error, () => m.window_failed())}</ErrorNote>
      )}
      <div className="flex flex-wrap items-center gap-4">
        <Button type="submit" isPending={isPending}>
          {m.window_save()}
        </Button>
        {isSuccess ? <output className="text-sm text-muted-foreground">{m.window_saved()}</output> : undefined}
      </div>
    </form>
  );
}

/** The studio's guest access window (days before and after a spot) and the time zone it counts days in. */
function GuestWindowSettings({ studioSlug }: { studioSlug: string }): ReactElement | undefined {
  const settings = useQuery(settingsQuery(studioSlug));
  if (settings.isPending) {
    return (
      <div aria-busy="true">
        <output className="sr-only">{m.common_loading()}</output>
      </div>
    );
  }
  // A studio switched in another tab is said once, by the console's notice; /me is rechecked.
  if (settings.isError && isStudioSwitch(settings.error)) {
    return undefined;
  }
  if (settings.isError) {
    return <ErrorNote>{guestFailureMessage(settings.error, () => m.window_load_failed())}</ErrorNote>;
  }
  return <WindowForm studioSlug={studioSlug} settings={settings.data} />;
}

export { GuestWindowSettings };
