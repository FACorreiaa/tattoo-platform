import type { ReactElement } from "react";

import { m } from "@/paraglide/messages.js";
import { ErrorIcon } from "@/ui/ErrorNote.tsx";

import type { News } from "./useCalendarNews.ts";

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

/** What was just done. The region is always there, so that words that come later are announced, politely. */
function CalendarNote({ id, news }: { id: string; news: News | undefined }): ReactElement {
  return <output id={id}>{news === undefined ? undefined : words(news)}</output>;
}

export { CalendarNote };
