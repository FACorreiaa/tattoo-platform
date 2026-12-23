import { useQueryClient } from "@tanstack/react-query";
import type { ReactElement, SubmitEvent } from "react";
import { useCallback, useMemo } from "react";

import { m } from "@/paraglide/messages.js";
import { Checkbox } from "@/ui/Checkbox.tsx";
import { TextField } from "@/ui/TextField.tsx";

import type { AgendaArtist, AgendaArtistInput } from "./agendaQueries.ts";
import { agendaKey, artistsQuery, saveArtist } from "./agendaQueries.ts";
import type { ArtistDraft, ArtistErrors } from "./artistForm.ts";
import { artistErrorsOf, checkArtist, draftOfArtist } from "./artistForm.ts";
import { SaveBar } from "./SaveBar.tsx";
import type { DraftForm } from "./useDraftForm.ts";
import { useDraftForm, useSetField } from "./useDraftForm.ts";
import { WeekFields } from "./WeekFields.tsx";

/** An artist's settings as typed. A save changes this artist alone in the list, so what is typed for another stays. */
function useArtistForm(studioSlug: string, artist: AgendaArtist): DraftForm<ArtistDraft, ArtistErrors, AgendaArtist> {
  const queryClient = useQueryClient();
  const { userId } = artist;
  const start = useMemo(() => draftOfArtist(artist), [artist]);
  return useDraftForm<ArtistDraft, ArtistErrors, AgendaArtistInput, AgendaArtist>({
    start,
    check: checkArtist,
    send: (input) => saveArtist(userId, input),
    refused: artistErrorsOf,
    onSaved: (stored) => {
      queryClient.setQueryData(artistsQuery(studioSlug).queryKey, (artists) =>
        artists?.map((each) => (each.userId === userId ? stored : each)),
      );
      void queryClient.invalidateQueries({ queryKey: agendaKey(studioSlug) });
      return draftOfArtist(stored);
    },
    failed: () => m.agenda_save_failed(),
  });
}

/** The public name, whether they take online bookings, and the weekly hours of one artist, saved together. */
function ArtistForm({ studioSlug, artist }: { studioSlug: string; artist: AgendaArtist }): ReactElement {
  const form = useArtistForm(studioSlug, artist);
  const { draft, change, errors, submit, fieldsRef } = form;
  const setName = useSetField(change, "displayName");
  const setBookable = useSetField(change, "bookableOnline");
  const setWeek = useSetField(change, "week");
  const send = useCallback(
    (event: SubmitEvent<HTMLFormElement>) => {
      event.preventDefault();
      submit();
    },
    [submit],
  );
  return (
    <form noValidate onSubmit={send} className="flex flex-col gap-8">
      <div ref={fieldsRef} className="flex flex-col gap-8">
        <TextField
          label={m.agenda_name_label()}
          description={m.agenda_name_hint()}
          autoComplete="off"
          isRequired
          value={draft.displayName}
          onChange={setName}
          error={errors.displayName}
        />
        <div>
          <Checkbox label={m.agenda_bookable_label()} isSelected={draft.bookableOnline} onChange={setBookable} />
          <p className="text-sm text-muted-foreground">{m.agenda_online_soon()}</p>
        </div>
        <WeekFields week={draft.week} errors={errors.ranges} error={errors.week} onChange={setWeek} />
      </div>
      <SaveBar form={form} variant="primary" label={m.agenda_artist_save()} saved={m.agenda_artist_saved()} />
    </form>
  );
}

export { ArtistForm };
