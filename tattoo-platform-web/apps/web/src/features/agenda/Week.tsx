import type { ReactElement } from "react";

import type { AgendaArtist } from "./agendaQueries.ts";
import { useAgendaSearch } from "./agendaSearch.ts";
import { AgendaState } from "./AgendaState.tsx";
import { artistNames } from "./agendaText.ts";
import { ArtistFilter } from "./ArtistFilter.tsx";
import { Requests } from "./Requests.tsx";
import { useWeek } from "./useWeek.ts";
import { ToClose, WeekDays } from "./WeekDays.tsx";
import { WeekHeading } from "./WeekHeading.tsx";

const NO_ARTISTS: readonly AgendaArtist[] = [];

/** What waits for an answer, then for an outcome, then the days of the week in the address, of one artist or of everyone. */
function Week({ studioSlug }: { studioSlug: string }): ReactElement {
  const { week, artist } = useAgendaSearch();
  const { data, error, refetch, last } = useWeek(studioSlug, week, artist);
  // The artists and what waits for the studio are the same in every week, so they stay while another one loads.
  const artists = last?.agenda.artists ?? NO_ARTISTS;
  // Someone who is no longer an artist has no agenda: everyone's is shown.
  const shown = artists.find(({ userId }) => userId === artist)?.userId;
  const names = artistNames(artists, shown === undefined);
  return (
    <>
      {artists.length > 1 ? <ArtistFilter artists={artists} artist={shown} week={week} /> : undefined}
      {/* The API narrows these to the artist: another one's are not shown as this one's. */}
      {last !== undefined && last.artist === artist ? (
        <>
          <Requests studioSlug={studioSlug} agenda={last.agenda} names={names} />
          <ToClose agenda={last.agenda} names={names} />
        </>
      ) : undefined}
      <div className="flex flex-col gap-6">
        <WeekHeading agenda={data} week={week} artist={artist} />
        <AgendaState data={data} error={error} refetch={refetch} />
        {data === undefined ? undefined : <WeekDays agenda={data} names={names} />}
      </div>
    </>
  );
}

export { Week };
