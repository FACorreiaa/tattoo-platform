import type { ReactElement } from "react";

import { m } from "@/paraglide/messages.js";
import { ErrorIcon } from "@/ui/ErrorNote.tsx";

import { CARD_ID } from "./cardId.ts";
import type { News } from "./useCalendarNews.ts";

const NOTE_ID = `${CARD_ID}-note`;

const WORDS: Readonly<Record<News, () => string>> = {
  connected: () => m.calendar_said_connected(),
  denied: () => m.calendar_said_denied(),
  failed: () => m.calendar_said_failed(),
  disconnected: () => m.calendar_said_disconnected(),
};

function words(news: News): ReactElement {
  return news === "failed" ? (
    <span className="flex items-start gap-2 pt-2 text-sm text-destructive">
      <ErrorIcon />
      <span>{WORDS.failed()}</span>
    </span>
  ) : (
    <span className="block pt-2 text-base">{WORDS[news]()}</span>
  );
}

/** The card's heading, and under it what was just done. */
function CalendarHeading({ said }: { said: News | undefined }): ReactElement {
  return (
    <div>
      <h3
        id={CARD_ID}
        tabIndex={-1}
        // Words that are there with the card are read with its heading, which has the focus.
        aria-describedby={said === undefined || said === "disconnected" ? undefined : NOTE_ID}
        className="scroll-mt-4 text-xl font-semibold"
      >
        {m.calendar_title()}
      </h3>
      {/* Always there, so that words that come later are announced, politely. */}
      <output id={NOTE_ID}>{said === undefined ? undefined : words(said)}</output>
    </div>
  );
}

export { CalendarHeading };
