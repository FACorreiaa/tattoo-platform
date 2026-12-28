import type { ReactElement } from "react";

import { useIsGuest } from "@/features/session/activeSession.ts";

import type { AgendaDays } from "./agendaDays.ts";
import type { ArtistNames } from "./agendaText.ts";
import { Reminders } from "./Reminders.tsx";
import { Requests } from "./Requests.tsx";
import { ToClose } from "./WeekDays.tsx";

interface WaitingProps {
  studioSlug: string;
  /** The last agenda there was. */
  agenda: AgendaDays;
  /** Whether it was asked for with the artist shown now. */
  isOwn: boolean;
  names: ArtistNames;
}

/**
 * What waits for staff, whatever the week shown: for an answer, to be sent, for an outcome. The API narrows the first
 * and the last to the artist, so another one's are not shown as this one's; the reminders are the whole studio's, and
 * their queue stays as it is meanwhile. A guest has none of those: staff send them.
 */
function Waiting({ studioSlug, agenda, isOwn, names }: WaitingProps): ReactElement {
  const isGuest = useIsGuest();
  return (
    <>
      {isOwn ? <Requests studioSlug={studioSlug} agenda={agenda} names={names} /> : undefined}
      {isGuest ? undefined : <Reminders studioSlug={studioSlug} count={agenda.remindersToSend} today={agenda.today} />}
      {isOwn ? <ToClose agenda={agenda} names={names} /> : undefined}
    </>
  );
}

export { Waiting };
