import { useCallback, useRef, useState } from "react";

import { m } from "@/paraglide/messages.js";

import type { Booked } from "./bookedNote.ts";
import type { News } from "./clientNews.ts";
import type { BookingConfirmed } from "./requestQueries.ts";
import type { AppointmentWarning } from "./sessionQueries.ts";

/** What a change of a session came to. */
interface Note {
  text: string;
  warnings?: readonly AppointmentWarning[];
  /** What the client still has to be told by hand. */
  news?: News | undefined;
  /** Whose client record a confirmed request went to. */
  client?: BookingConfirmed["client"];
}

interface Said extends Note {
  /** It did not go through. */
  isError?: boolean;
  /** Counts up, so words said twice are new ones; 0 for the booking that led to the page. */
  turn: number;
}

interface SaidState {
  said: Said | undefined;
  say: (said: Omit<Said, "turn"> | undefined) => void;
}

/** What is said on a session's page: first about the booking that led there, when one did. */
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

export type { Note, Said };
export { useSaid };
