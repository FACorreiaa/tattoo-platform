import type { ReactElement } from "react";

import type { ActiveSession } from "@/features/session/RequireSession.tsx";

import type { Booked } from "./bookedNote.ts";
import { SessionHeader } from "./SessionHeader.tsx";
import { SessionNote } from "./SessionNote.tsx";
import { SessionTerms } from "./SessionTerms.tsx";
import { SessionWork } from "./SessionWork.tsx";
import type { OneSession } from "./useSession.ts";
import { useSessionDesk } from "./useSessionDesk.ts";
import { useShown } from "./useShown.ts";

const HEADING_ID = "session-title";

interface SessionViewProps extends OneSession {
  studio: ActiveSession["studio"];
  /** What the booking that led here left to say; undefined when none did. */
  booked: Booked | undefined;
}

/** One session: who it is for, how it stands, what can be done with it, and what was agreed. */
function SessionView({ studio, session: read, agenda, booked }: SessionViewProps): ReactElement {
  const desk = useSessionDesk(studio.slug, read, booked);
  const { said } = desk;
  const { session, isLapsed } = useShown(read);
  return (
    <article aria-labelledby={HEADING_ID} className="flex flex-col gap-8">
      <SessionHeader id={HEADING_ID} studioName={studio.name} session={session} />
      {said === undefined ? undefined : (
        // An open request is there to be answered first.
        <SessionNote key={said.turn} said={said} variant={session.status === "requested" ? "ghost" : "primary"} />
      )}
      <SessionWork session={session} agenda={agenda} desk={desk} isLapsed={isLapsed} />
      <SessionTerms session={session} agenda={agenda} desk={desk} />
    </article>
  );
}

export { SessionView };
