import { useNavigate } from "@tanstack/react-router";
import type { ReactElement } from "react";
import { useCallback, useMemo } from "react";

import { m } from "@/paraglide/messages.js";
import { Select } from "@/ui/Select.tsx";

import type { AgendaArtist } from "./agendaQueries.ts";
import { agendaSearch, useAgendaSearch } from "./agendaSearch.ts";
import { artistLabel } from "./artistForm.ts";

const EVERYONE = "";

interface ArtistFilterProps {
  artists: readonly AgendaArtist[];
  /** The artist shown; undefined for everyone. */
  artist: string | undefined;
  week: string | undefined;
}

/** Whose agenda is shown, kept in the address with the rest. */
function ArtistFilter({ artists, artist, week }: ArtistFilterProps): ReactElement {
  const navigate = useNavigate();
  const { reminders } = useAgendaSearch();
  const options = useMemo(
    () => [
      { value: EVERYONE, label: m.agenda_all_artists() },
      ...artists.map((each) => ({ value: each.userId, label: artistLabel(each) })),
    ],
    [artists],
  );
  const choose = useCallback(
    (chosen: string) => {
      const search = agendaSearch({ week, artist: chosen === EVERYONE ? undefined : chosen, reminders });
      void navigate({ to: "/app/agenda", search, resetScroll: false });
    },
    [navigate, reminders, week],
  );
  return (
    <Select
      label={m.agenda_artist()}
      value={artist ?? EVERYONE}
      onChange={choose}
      options={options}
      className="max-w-(--container-prose)"
    />
  );
}

export { ArtistFilter };
