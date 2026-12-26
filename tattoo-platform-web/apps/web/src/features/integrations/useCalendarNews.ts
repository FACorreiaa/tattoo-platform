import { useLocation, useNavigate, useSearch } from "@tanstack/react-router";
import { useCallback, useEffect, useState } from "react";

import { CARD_ID, cardHeading } from "./cardId.ts";

/** What Google's way back says came of connecting. */
type Outcome = "connected" | "denied" | "failed";
type News = Outcome | "disconnected";

interface CalendarNews {
  news: News | undefined;
  /** The artist came to this page for the card: from Google, or by a link to it. */
  isAwaited: boolean;
  /** It was disconnected here: the button that did it has gone. */
  onDisconnected: () => void;
}

const OUTCOMES: readonly string[] = ["connected", "denied", "failed"] satisfies readonly Outcome[];

function isOutcome(value: unknown): value is Outcome {
  return typeof value === "string" && OUTCOMES.includes(value);
}

/**
 * What to say at the card. `?calendar=` in the address, where Google's way back ends, is said once: it leaves the
 * address at once, in place, so that neither a reload nor "back" says it again.
 */
function useCalendarNews(): CalendarNews {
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
  const onDisconnected = useCallback(() => {
    setNews("disconnected");
  }, []);
  return { news, isAwaited: news !== undefined || isLinked, onDisconnected };
}

/** Takes the focus to the card's heading, at the top of the screen, once for each `reason`; not without one. */
function useGoToCard(reason: string | undefined, headingId?: string): void {
  useEffect(() => {
    if (reason !== undefined) {
      const heading = cardHeading(headingId);
      heading?.focus({ preventScroll: true });
      heading?.scrollIntoView({ block: "start" });
    }
  }, [headingId, reason]);
}

export type { News };
export { useCalendarNews, useGoToCard };
