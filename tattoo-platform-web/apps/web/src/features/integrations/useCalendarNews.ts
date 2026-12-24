import { useLocation, useNavigate, useSearch } from "@tanstack/react-router";
import type { RefObject } from "react";
import { useCallback, useEffect, useRef, useState } from "react";

import { CARD_ID } from "./cardId.ts";

/** What Google's way back says came of connecting. */
type Outcome = "connected" | "denied" | "failed";
type News = Outcome | "disconnected";

interface CalendarNews {
  news: News | undefined;
  /** It was disconnected here: the button that did it has gone. */
  onDisconnected: () => void;
  headingRef: RefObject<HTMLHeadingElement | null>;
}

const OUTCOMES: readonly string[] = ["connected", "denied", "failed"] satisfies readonly Outcome[];

function isOutcome(value: unknown): value is Outcome {
  return typeof value === "string" && OUTCOMES.includes(value);
}

/** The heading at the top of the screen, so that the card is under it, with the focus. */
function goTo(heading: HTMLElement | null): void {
  heading?.focus({ preventScroll: true });
  heading?.scrollIntoView({ block: "start" });
}

/**
 * What to say at the card, with the focus on its heading. `?calendar=` in the address, where Google's way back ends,
 * is said once: it leaves the address at once, in place, so that neither a reload nor "back" says it again. A link to
 * the card (`#agenda-calendar`) takes the focus there too.
 */
function useCalendarNews(isShown: boolean): CalendarNews {
  const headingRef = useRef<HTMLHeadingElement>(null);
  // Read here and not by the route's `validateSearch`: a route's options ship with every public page.
  const { calendar }: Readonly<Record<string, unknown>> = useSearch({ strict: false });
  const isLinked = useLocation({ select: ({ hash }) => hash === CARD_ID });
  const navigate = useNavigate();
  const [news, setNews] = useState<News | undefined>(() => (isOutcome(calendar) ? calendar : undefined));
  useEffect(() => {
    if (calendar !== undefined) {
      void navigate({ to: "/app/agenda/settings", search: {}, replace: true, resetScroll: false });
    }
  }, [calendar, navigate]);
  useEffect(() => {
    if (isShown && (news !== undefined || isLinked)) {
      goTo(headingRef.current);
    }
  }, [isLinked, isShown, news]);
  const onDisconnected = useCallback(() => {
    setNews("disconnected");
  }, []);
  return { news, onDisconnected, headingRef };
}

export type { News };
export { useCalendarNews };
