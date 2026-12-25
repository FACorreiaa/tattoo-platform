import { useLocation, useNavigate, useSearch } from "@tanstack/react-router";
import { useCallback, useEffect, useState } from "react";

import { INSTAGRAM_ID } from "./instagramQueries.ts";

/** What Instagram's way back says came of connecting. */
type Outcome = "connected" | "denied" | "failed" | "permission";
type InstagramNews = Outcome | "disconnected";

const OUTCOMES: readonly string[] = ["connected", "denied", "failed", "permission"] satisfies readonly Outcome[];

function isOutcome(value: unknown): value is Outcome {
  return typeof value === "string" && OUTCOMES.includes(value);
}

interface News {
  news: InstagramNews | undefined;
  /** The owner came to this page for the card: from Instagram, or by a link to it. */
  isAwaited: boolean;
  onDisconnected: () => void;
}

/** What to say at the card. `?instagram=` leaves the address at once, so that a reload does not say it again. */
function useInstagramNews(): News {
  // Read here and not by the route's `validateSearch`: a route's options ship with every public page.
  const { instagram }: Readonly<Record<string, unknown>> = useSearch({ strict: false });
  const isLinked = useLocation({ select: ({ hash }) => hash === INSTAGRAM_ID });
  const navigate = useNavigate();
  const [news, setNews] = useState<InstagramNews | undefined>(() => (isOutcome(instagram) ? instagram : undefined));
  useEffect(() => {
    if (instagram !== undefined) {
      void navigate({ to: "/app/studio", search: {}, replace: true, resetScroll: false });
    }
  }, [instagram, navigate]);
  const onDisconnected = useCallback(() => {
    setNews("disconnected");
  }, []);
  return { news, isAwaited: news !== undefined || isLinked, onDisconnected };
}

export type { InstagramNews };
export { useInstagramNews };
