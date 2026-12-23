import type { ReactElement } from "react";
import { useEffect, useMemo } from "react";

import type { ActiveSession } from "@/features/session/RequireSession.tsx";
import { m } from "@/paraglide/messages.js";
import { ErrorNote } from "@/ui/ErrorNote.tsx";

import { AgendaFailed } from "./AgendaFailed.tsx";
import { bookedNoteFor, forgetBooked } from "./bookedNote.ts";
import { FormSkeleton } from "./FormSkeleton.tsx";
import { AgendaBackLink } from "./PageTitle.tsx";
import { SessionView } from "./SessionView.tsx";
import { useSession } from "./useSession.ts";

interface SessionDetailProps {
  studio: ActiveSession["studio"];
  appointmentId: string;
}

/** One session, or why it is not shown. */
function SessionDetail({ studio, appointmentId }: SessionDetailProps): ReactElement {
  const { read, isGone, error, refetch } = useSession(studio.slug, appointmentId);
  const booked = useMemo(() => bookedNoteFor(appointmentId), [appointmentId]);
  useEffect(forgetBooked, []);
  if (read !== undefined && !isGone) {
    return <SessionView studio={studio} session={read.session} agenda={read.agenda} booked={booked} />;
  }
  return (
    <div className="flex flex-col gap-8">
      <AgendaBackLink />
      {error === null ? <FormSkeleton /> : undefined}
      {isGone ? <ErrorNote>{m.session_not_found()}</ErrorNote> : undefined}
      {error === null || isGone ? undefined : (
        <AgendaFailed error={error} failed={m.session_failed} refetch={refetch} />
      )}
    </div>
  );
}

export { SessionDetail };
