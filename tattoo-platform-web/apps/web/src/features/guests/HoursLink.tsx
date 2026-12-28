import { Link } from "@tanstack/react-router";
import type { ReactElement } from "react";
import { useMemo } from "react";

import { m } from "@/paraglide/messages.js";
import { linkButtonStyles } from "@/ui/buttonStyles.ts";

import type { GuestSpot } from "./guestQueries.ts";

/** To the guest's hours in the agenda, without which nobody can ask them for a time. */
function HoursLink({ spot: { guestName, userId } }: { spot: GuestSpot }): ReactElement {
  const search = useMemo(() => ({ artist: userId }), [userId]);
  return (
    <Link
      to="/app/agenda/settings"
      search={search}
      aria-label={m.guest_hours_named({ name: guestName })}
      className={linkButtonStyles("ghost")}
    >
      {m.guest_hours()}
    </Link>
  );
}

export { HoursLink };
