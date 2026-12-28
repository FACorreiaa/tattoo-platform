import { useQuery } from "@tanstack/react-query";
import type { ReactElement } from "react";
import { useMemo, useState } from "react";

import { LoadState } from "@/features/campaigns/LoadState.tsx";
import type { MemberRole } from "@/lib/members.ts";
import { m } from "@/paraglide/messages.js";
import { Select } from "@/ui/Select.tsx";

import { artistsQuery } from "./agendaQueries.ts";
import { useAgendaSearch } from "./agendaSearch.ts";
import { artistLabel } from "./artistForm.ts";
import { ArtistPanel } from "./ArtistPanel.tsx";

interface ArtistPanelsProps {
  studioSlug: string;
  role: MemberRole;
  /** The signed-in user's: `/me` gives no id, and an email is one user's alone. */
  email: string;
}

/**
 * The studio's artists, one at a time: with more than one, a select says whose agenda this is and starts at the
 * one in the address, as the guest spots link to, or at the user's own. The others stay in the page, hidden, so nothing typed there is lost.
 */
function ArtistPanels({ studioSlug, role, email }: ArtistPanelsProps): ReactElement {
  const artists = useQuery(artistsQuery(studioSlug));
  const { artist: linked } = useAgendaSearch();
  const [chosen, setChosen] = useState<string>();
  const options = useMemo(
    () => (artists.data ?? []).map((artist) => ({ value: artist.userId, label: artistLabel(artist) })),
    [artists.data],
  );
  if (artists.data === undefined) {
    return <LoadState isPending={artists.isPending} error={artists.error} failed={m.agenda_settings_failed} />;
  }
  const own = artists.data.find((artist) => artist.email === email);
  const first = artists.data.find(({ userId }) => userId === linked) ?? own ?? artists.data[0];
  const shown = chosen ?? first?.userId;
  if (shown === undefined) {
    return <p className="text-base text-muted-foreground">{m.agenda_no_artists()}</p>;
  }
  return (
    <div className="flex max-w-(--container-prose) flex-col gap-8">
      {options.length > 1 ? (
        <Select label={m.agenda_artist()} value={shown} onChange={setChosen} options={options} />
      ) : undefined}
      {artists.data.map((artist) => (
        <ArtistPanel
          key={artist.userId}
          studioSlug={studioSlug}
          artist={artist}
          canEdit={role === "owner" || (role === "artist" && artist === own)}
          isOwn={artist === own && role !== "assistant"}
          isHidden={artist.userId !== shown}
        />
      ))}
    </div>
  );
}

export { ArtistPanels };
