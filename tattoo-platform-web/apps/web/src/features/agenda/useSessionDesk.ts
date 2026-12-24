import { useQueryClient } from "@tanstack/react-query";
import { useState } from "react";

import { codeOf, isStudioSwitch } from "@/lib/apiFailure.ts";
import { m } from "@/paraglide/messages.js";

import type { Appointment } from "./agendaQueries.ts";
import { agendaFailureMessage } from "./agendaQueries.ts";
import type { Booked } from "./bookedNote.ts";
import { outdatedText } from "./requestText.ts";
import { isSessionGone, sessionQuery } from "./sessionQueries.ts";
import { useRefreshSessions } from "./useRefreshSessions.ts";
import type { Fate, Said } from "./useSaid.ts";
import { useSaid } from "./useSaid.ts";

/** The form that is open in place of the buttons. */
type Panel = "complete" | "move";

interface SessionDesk {
  studioSlug: string;
  panel?: Panel;
  /** The form just left without saving: focus goes back to the button that opens it. */
  left?: Panel;
  open: (panel: Panel) => void;
  leave: () => void;
  said: Said | undefined;
  /** Shows a session as the API stored it, with every other page out of date. */
  store: (session: Appointment) => void;
  /** After a change: closes the form and says what was done, or what became of the session instead. */
  finish: (fate: Fate) => void;
  /** Reads again whatever a change leaves out of date. */
  refresh: () => void;
  /** After a refusal: when someone else changed the session first, reads it again and says so. */
  recheck: (error: Error) => void;
  /** The same, for a change that has no form to say why it failed. */
  fail: (error: Error) => void;
}

function failureText(error: unknown): string {
  return agendaFailureMessage(error, m.session_change_failed);
}

/** `said`, without its message to the client once the session has changed since: it would tell them the old time. */
function saidOf(said: Said | undefined, revision: number): Said | undefined {
  return said?.news !== undefined && said.news.revision < revision ? { ...said, news: undefined } : said;
}

/** What is open on a session's page, and what its last change came to. */
function useSessionDesk(
  studioSlug: string,
  { id, intakeId, revision, status }: Pick<Appointment, "id" | "intakeId" | "revision" | "status">,
  booked: Booked | undefined,
): SessionDesk {
  const queryClient = useQueryClient();
  const refresh = useRefreshSessions(studioSlug, intakeId);
  const [place, setPlace] = useState<Partial<Record<"left" | "panel", Panel>>>({});
  const { said, say } = useSaid(booked);
  const { queryKey } = sessionQuery(studioSlug, id);
  const recheck = async (error: Error): Promise<void> => {
    const isOutdated = codeOf(error) === "invalid_transition";
    if (!isOutdated && !isSessionGone(error)) {
      return;
    }
    await queryClient.invalidateQueries({ queryKey });
    // Asked before the rest is read again, which puts the session itself out of date once more.
    const now =
      queryClient.getQueryState(queryKey)?.isInvalidated === false ? queryClient.getQueryData(queryKey) : undefined;
    refresh();
    if (isOutdated) {
      setPlace({});
      say({ text: outdatedText(status, now), isError: true });
    }
  };
  return {
    studioSlug,
    ...place,
    said: saidOf(said, revision),
    open: (next) => {
      say(undefined);
      setPlace({ panel: next });
    },
    leave: () => {
      setPlace(place.panel === undefined ? {} : { left: place.panel });
    },
    store: (session) => {
      // Only a read has the WhatsApp link, which no change here changes.
      queryClient.setQueryData(queryKey, (current) => ({
        ...session,
        ...(current?.whatsappUrl === undefined ? {} : { whatsappUrl: current.whatsappUrl }),
      }));
      refresh();
    },
    finish: (fate) => {
      setPlace({});
      say(fate);
    },
    refresh,
    recheck: (error) => {
      void recheck(error);
    },
    fail: (error) => {
      if (codeOf(error) !== "invalid_transition" && !isSessionGone(error) && !isStudioSwitch(error)) {
        const failed = status === "requested" ? m.request_answer_failed : m.session_change_failed;
        say({ text: agendaFailureMessage(error, failed), isError: true });
      }
      void recheck(error);
    },
  };
}

export type { Panel, SessionDesk };
export { failureText, useSessionDesk };
