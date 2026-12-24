import { useCallback, useRef, useState } from "react";

import type { ClientRef } from "@/features/clients/clientQueries.ts";
import { m } from "@/paraglide/messages.js";

import type { Booked } from "./bookedNote.ts";
import type { News } from "./clientNews.ts";
import type { AppointmentWarning } from "./sessionQueries.ts";

interface ConfirmedClient extends ClientRef {
  /** Whether the record is a new one; undefined when that is not known any more. */
  created?: boolean;
}

/** What a change of a session came to. */
interface Note {
  text: string;
  warnings?: readonly AppointmentWarning[];
  /** What the client still has to be told by hand. */
  news?: News | undefined;
  /** Whose client record a confirmed request went to. */
  client?: ConfirmedClient | undefined;
}

/** A message to the client that did not go with what was done. */
interface Unsent {
  /** That it was not sent, or may not have been. */
  lead: string;
  text: string;
}

/** What became of something, whether it went through or not. */
interface Fate extends Note {
  /** It did not go through. */
  isError?: boolean;
  /** What staff wrote with it, given back. */
  unsent?: Unsent | undefined;
}

interface Said extends Fate {
  /** Counts up, so words said twice are new ones; 0 for the booking that led to the page. */
  turn: number;
}

interface SaidState {
  said: Said | undefined;
  say: (said: Fate | undefined) => void;
}

/** What is said on a session's page: first about the booking that led there, when one did. */
function useSaid(booked: Booked | undefined): SaidState {
  const turns = useRef(0);
  const [said, setSaid] = useState<Said | undefined>(
    booked === undefined ? undefined : { text: m.session_booked(), ...booked, turn: 0 },
  );
  const say = useCallback((next: Fate | undefined) => {
    turns.current += 1;
    setSaid(next === undefined ? undefined : { ...next, turn: turns.current });
  }, []);
  return { said, say };
}

export type { Fate, Note, Said };
export { useSaid };
