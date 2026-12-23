import { useQuery } from "@tanstack/react-query";
import type { ReactElement } from "react";

import { weekQuery } from "./agendaDays.ts";
import type { AgendaArtist } from "./agendaQueries.ts";
import { useAgendaSearch } from "./agendaSearch.ts";
import { AgendaState } from "./AgendaState.tsx";
import { artistNames } from "./agendaText.ts";
import { ArtistFilter } from "./ArtistFilter.tsx";
import { ToClose, WeekDays } from "./WeekDays.tsx";
import { WeekHeading } from "./WeekHeading.tsx";

const NO_ARTISTS: readonly AgendaArtist[] = [];

/** What waits for an outcome, then the days of the week in the address, of one artist or of everyone. */
function Week({ studioSlug }: { studioSlug: string }): ReactElement {
  const { week, artist } = useAgendaSearch();
  const { data, error, refetch } = useQuery(weekQuery(studioSlug, week, artist));
  const artists = data?.artists ?? NO_ARTISTS;
  // Someone who is no longer an artist has no agenda: everyone's is shown.
  const shown = artists.find(({ userId }) => userId === artist)?.userId;
  const names = artistNames(artists, shown === undefined);
  return (
    <>
      {artists.length > 1 ? <ArtistFilter artists={artists} artist={shown} week={week} /> : undefined}
      {data === undefined ? undefined : <ToClose agenda={data} names={names} />}
      <div className="flex flex-col gap-6">
        <WeekHeading agenda={data} week={week} artist={artist} />
        <AgendaState data={data} error={error} refetch={refetch} />
        {data === undefined ? undefined : <WeekDays agenda={data} names={names} />}
      </div>
    </>
  );
}

export { Week };
