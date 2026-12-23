import { useQueryClient } from "@tanstack/react-query";
import { useCallback, useRef, useState } from "react";

import { codeOf, isStudioSwitch } from "@/lib/apiFailure.ts";
import { m } from "@/paraglide/messages.js";

import type { Appointment } from "./agendaQueries.ts";
import { agendaFailureMessage } from "./agendaQueries.ts";
import type { Booked } from "./bookedNote.ts";
import type { News } from "./clientNews.ts";
import type { AppointmentWarning } from "./sessionQueries.ts";
import { isSessionGone, sessionQuery } from "./sessionQueries.ts";
import { useRefreshSessions } from "./useRefreshSessions.ts";

/** What the last change of the session came to. */
interface Said {
  text: string;
  warnings?: readonly AppointmentWarning[];
  /** What the client still has to be told by hand. */
  news?: News | undefined;
  isError?: boolean;
  /** Counts up, so words said twice are new ones; 0 for the booking that led to the page. */
  turn: number;
}

/** The form that is open in place of the buttons. */
type Panel = "complete" | "move";

interface SessionDesk {
  panel?: Panel;
  /** The form just left without saving: focus goes back to the button that opens it. */
  left?: Panel;
  open: (panel: Panel) => void;
  leave: () => void;
  said: Said | undefined;
  /** Shows a session as the API stored it, with every other page out of date. */
  store: (session: Appointment) => void;
  /** After a change: closes the form and says what was done. */
  finish: (text: string, more?: Pick<Said, "news" | "warnings">) => void;
  /** After a refusal: when someone else changed the session first, reads it again and says so. */
  recheck: (error: Error) => void;
  /** The same, for a change that has no form to say why it failed. */
  fail: (error: Error) => void;
}

function failureText(error: unknown): string {
  return agendaFailureMessage(error, m.session_change_failed);
}

interface SaidState {
  said: Said | undefined;
  say: (said: Omit<Said, "turn"> | undefined) => void;
}

function useSaid(booked: Booked | undefined): SaidState {
  const turns = useRef(0);
  const [said, setSaid] = useState<Said | undefined>(
    booked === undefined ? undefined : { text: m.session_booked(), ...booked, turn: 0 },
  );
  const say = useCallback((next: Omit<Said, "turn"> | undefined) => {
    turns.current += 1;
    setSaid(next === undefined ? undefined : { ...next, turn: turns.current });
  }, []);
  return { said, say };
}

/** What is open on a session's page, and what its last change came to. */
function useSessionDesk(
  studioSlug: string,
  { id, intakeId }: Pick<Appointment, "id" | "intakeId">,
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
    const isShown = queryClient.getQueryState(queryKey)?.isInvalidated === false;
    refresh();
    if (isOutdated) {
      setPlace({});
      say({ text: isShown ? m.session_changed_elsewhere() : m.session_changed_reload(), isError: true });
    }
  };
  return {
    ...place,
    said,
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
    finish: (text, more = {}) => {
      setPlace({});
      say({ text, ...more });
    },
    recheck: (error) => {
      void recheck(error);
    },
    fail: (error) => {
      if (codeOf(error) !== "invalid_transition" && !isSessionGone(error) && !isStudioSwitch(error)) {
        say({ text: failureText(error), isError: true });
      }
      void recheck(error);
    },
  };
}

export type { Panel, Said, SessionDesk };
export { failureText, useSessionDesk };
