import type { ReactElement } from "react";
import { useCallback, useState } from "react";

import { dayTitle } from "@/lib/studioText.ts";
import { m } from "@/paraglide/messages.js";
import { Button } from "@/ui/Button.tsx";
import { ErrorNote } from "@/ui/ErrorNote.tsx";

import { noteRefusal } from "./bookingAnswers.ts";
import { todayIn } from "./bookingText.ts";
import type { FreeTimes } from "./useFreeTimes.ts";

const MUTED = "text-base text-muted-foreground";
/** The offer changed under the form: another try would get the same answer. */
const GONE: ReadonlySet<string> = new Set(["booking_closed", "studio_not_found"]);

/** As a `ref`: the element takes the focus of the button it replaced. */
function takeFocus(element: HTMLElement | null): void {
  element?.focus();
}

/** Why the times are not there, and another try where one can help. */
function TimesFailure({ code, onRetry }: { code: string; onRetry: () => void }): ReactElement {
  if (GONE.has(code)) {
    return <ErrorNote>{noteRefusal(code)}</ErrorNote>;
  }
  return (
    <div className="flex flex-col items-start gap-4">
      <ErrorNote>{code === "too_many_requests" ? m.book_slots_too_many() : m.book_slots_failed()}</ErrorNote>
      <Button onPress={onRetry}>{m.common_retry()}</Button>
    </div>
  );
}

interface MoreDaysProps {
  times: FreeTimes;
  timeZone: string;
  /** How many days with free times are on the page, at most. */
  shownDays: number;
  onMoreDays: () => void;
  onRetry: () => void;
}

/** After the days: more of them, that there are none so far or no more, or why they could not be read. */
function MoreDays({ times, timeZone, shownDays, onMoreDays, onRetry }: MoreDaysProps): ReactElement {
  const [hasPressed, setHasPressed] = useState(false);
  const { days, isLoading, isEverything, failure, until } = times;
  const press = useCallback(() => {
    setHasPressed(true);
    onMoreDays();
  }, [onMoreDays]);
  if (failure !== undefined) {
    return <TimesFailure code={failure} onRetry={onRetry} />;
  }
  if (until === undefined) {
    return <output className={MUTED}>{m.common_loading()}</output>;
  }
  if (isEverything && days.size <= shownDays && !isLoading) {
    // In place of the button that was pressed, so it takes the focus; nobody asked when it is there from the start.
    return (
      <p ref={hasPressed ? takeFocus : undefined} tabIndex={-1} className={MUTED}>
        {days.size === 0 ? m.book_slots_none() : m.book_slots_no_more()}
      </p>
    );
  }
  return (
    <div className="flex flex-col items-start gap-4">
      <output className={MUTED}>
        {days.size === 0 ? m.book_slots_none_until({ date: dayTitle(until, todayIn(timeZone)) }) : undefined}
      </output>
      <Button isPending={isLoading} onPress={press}>
        {m.book_more_days()}
      </Button>
    </div>
  );
}

export { MoreDays };
