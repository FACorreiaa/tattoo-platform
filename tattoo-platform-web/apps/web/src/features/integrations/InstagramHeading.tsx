import type { ReactElement } from "react";

import { m } from "@/paraglide/messages.js";
import { ErrorIcon } from "@/ui/ErrorNote.tsx";

import { INSTAGRAM_ID } from "./instagramQueries.ts";
import type { InstagramNews } from "./useInstagramNews.ts";

const NOTE_ID = `${INSTAGRAM_ID}-note`;

const WORDS: Readonly<Record<InstagramNews, () => string>> = {
  connected: () => m.instagram_said_connected(),
  denied: () => m.instagram_said_denied(),
  permission: () => m.instagram_said_permission(),
  failed: () => m.instagram_said_failed(),
  disconnected: () => m.instagram_said_disconnected(),
};

function words(news: InstagramNews): ReactElement {
  return news === "failed" || news === "permission" ? (
    <span className="flex items-start gap-2 pt-2 text-sm text-destructive">
      <ErrorIcon />
      <span>{WORDS[news]()}</span>
    </span>
  ) : (
    <span className="block pt-2 text-base">{WORDS[news]()}</span>
  );
}

/** The card's heading, and under it what was just done. */
function InstagramHeading({ said }: { said: InstagramNews | undefined }): ReactElement {
  return (
    <div>
      <h2
        id={INSTAGRAM_ID}
        tabIndex={-1}
        // Words that are there with the card are read with its heading, which has the focus.
        aria-describedby={said === undefined || said === "disconnected" ? undefined : NOTE_ID}
        className="scroll-mt-4 text-xl font-semibold"
      >
        {m.instagram_title()}
      </h2>
      {/* Always there, so that words that come later are announced, politely. */}
      <output id={NOTE_ID}>{said === undefined ? undefined : words(said)}</output>
    </div>
  );
}

export { InstagramHeading };
