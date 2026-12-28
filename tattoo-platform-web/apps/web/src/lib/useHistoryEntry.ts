import type { RouterHistory } from "@tanstack/react-router";
import { useRouter } from "@tanstack/react-router";
import { useState } from "react";

function entryOf({ location }: RouterHistory): string {
  const { __TSR_key: key = "" } = location.state;
  return key;
}

/**
 * This page's entry in the browser's history: the same when a change of language remounts the page, and another for a
 * new visit. Read once: on the way to another page the history is already at that page's, with this one still on the
 * screen.
 */
function useHistoryEntry(): string {
  const { history } = useRouter();
  // oxlint-disable-next-line react/hook-use-state -- never set again: the first entry names the visit
  const [entry] = useState(() => entryOf(history));
  return entry;
}

export { useHistoryEntry };
