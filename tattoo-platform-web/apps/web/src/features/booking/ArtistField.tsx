import type { ReactElement } from "react";
import { useCallback, useMemo } from "react";

import { m } from "@/paraglide/messages.js";
import { ChipGroup } from "@/ui/ChipGroup.tsx";

import type { BookingAnswers } from "./bookingAnswers.ts";
import type { PublicBooking } from "./bookingApi.ts";

interface ArtistFieldProps {
  artists: PublicBooking["artists"];
  value: string;
  error: string | undefined;
  onChange: (patch: Partial<BookingAnswers>) => void;
}

/** Who with: a choice when there is one to make. */
function ArtistField({ artists, value, error, onChange }: ArtistFieldProps): ReactElement {
  const options = useMemo(() => artists.map(({ id, displayName }) => ({ value: id, label: displayName })), [artists]);
  const change = useCallback(
    (artistId: string) => {
      // The days and hours are each artist's own.
      onChange({ artistId, day: "", startsAt: "" });
    },
    [onChange],
  );
  const [only] = artists;
  if (artists.length === 1 && only !== undefined) {
    return <p className="text-base">{m.book_with({ artist: only.displayName })}</p>;
  }
  return <ChipGroup label={m.book_artist_label()} value={value} onChange={change} options={options} error={error} />;
}

export { ArtistField };
