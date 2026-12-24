import { useQuery } from "@tanstack/react-query";
import { Link } from "@tanstack/react-router";
import type { ReactElement } from "react";

import { PAGE_LINK } from "@/features/agenda/pageLink.ts";
import { standing, useActiveSession } from "@/features/session/activeSession.ts";
import { m } from "@/paraglide/messages.js";

import { useConnectionQuery } from "./calendarQueries.ts";
import { CARD_ID } from "./cardId.ts";
import { WarningNote } from "./WarningNote.tsx";

/**
 * On the agenda, for the artist whose calendar Google cut off: one line, and the way to the card. Nothing while that
 * is not known, and nothing asked for who has no agenda of their own.
 */
function CalendarBanner({ studioSlug }: { studioSlug: string }): ReactElement | undefined {
  const { role } = standing(useActiveSession());
  const { data } = useQuery({ ...useConnectionQuery(studioSlug), enabled: role === "owner" || role === "artist" });
  return data?.status === "needs_reauth" ? (
    <WarningNote>
      <p>{m.calendar_banner()}</p>
      <Link to="/app/agenda/settings" hash={CARD_ID} className={PAGE_LINK}>
        {m.calendar_reconnect()}
      </Link>
    </WarningNote>
  ) : undefined;
}

export { CalendarBanner };
