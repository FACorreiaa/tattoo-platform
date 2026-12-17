import { useQuery } from "@tanstack/react-query";
import type { ReactElement } from "react";
import { useMemo } from "react";

import { spotsQuery } from "@/features/guests/guestQueries.ts";
import { formatSpotDates } from "@/lib/members.ts";
import { m } from "@/paraglide/messages.js";
import { Select } from "@/ui/Select.tsx";

interface SpotFieldProps {
  studioSlug: string;
  value: string;
  onChange: (spotId: string) => void;
  error?: string | undefined;
}

/** The guest spot a `guest_spot` campaign announces: only spots that are confirmed and set to be announced. */
function SpotField({ studioSlug, value, onChange, error }: SpotFieldProps): ReactElement {
  const spots = useQuery(spotsQuery(studioSlug));
  const options = useMemo(
    () => [
      { value: "", label: m.campaign_spot_choose() },
      ...(spots.data ?? [])
        .filter((spot) => spot.status === "confirmed" && spot.announce)
        .map((spot) => ({
          value: spot.id,
          label: m.campaign_spot_option({ guest: spot.guestName, dates: formatSpotDates(spot) }),
        })),
    ],
    [spots.data],
  );
  const none = spots.isSuccess && options.length === 1;
  return (
    <div className="flex flex-col gap-2">
      <Select label={m.campaign_spot_label()} value={value} onChange={onChange} options={options} error={error} />
      {none ? <p className="text-sm text-muted-foreground">{m.campaign_spot_none()}</p> : undefined}
    </div>
  );
}

export type { SpotFieldProps };
export { SpotField };
