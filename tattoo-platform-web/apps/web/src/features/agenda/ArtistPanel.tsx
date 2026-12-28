import type { ReactElement } from "react";

import { CalendarCard } from "@/features/integrations/CalendarCard.tsx";

import type { AgendaArtist } from "./agendaQueries.ts";
import { artistLabel } from "./artistForm.ts";
import { ArtistForm } from "./ArtistForm.tsx";
import { ArtistHours } from "./ArtistHours.tsx";
import { TimeOff } from "./TimeOff.tsx";

interface ArtistPanelProps {
  studioSlug: string;
  artist: AgendaArtist;
  canEdit: boolean;
  /** It is the signed-in user's own: the calendar they connect is with it. */
  isOwn: boolean;
  isHidden: boolean;
}

/** One artist: their name and hours, as a form or to read, their own calendar, then their time off. */
function ArtistPanel({ studioSlug, artist, canEdit, isOwn, isHidden }: ArtistPanelProps): ReactElement {
  const headingId = `artist-${artist.userId}`;
  const name = artistLabel(artist);
  return (
    <section aria-labelledby={headingId} hidden={isHidden}>
      <div className="flex flex-col gap-12">
        <div className="flex flex-col gap-6">
          <div className="flex flex-col gap-1">
            <h2 id={headingId} className="text-xl font-semibold wrap-anywhere">
              {name}
            </h2>
            {name === artist.email ? undefined : (
              <p className="text-sm wrap-anywhere text-muted-foreground">{artist.email}</p>
            )}
          </div>
          {canEdit ? <ArtistForm studioSlug={studioSlug} artist={artist} /> : <ArtistHours artist={artist} />}
        </div>
        {isOwn ? <CalendarCard studioSlug={studioSlug} /> : undefined}
        <TimeOff studioSlug={studioSlug} artistId={artist.userId} canEdit={canEdit} />
      </div>
    </section>
  );
}

export { ArtistPanel };
