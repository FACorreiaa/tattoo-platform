import type { ReactElement } from "react";
import { useCallback, useState } from "react";

import { dayTitle } from "@/lib/studioText.ts";
import { m } from "@/paraglide/messages.js";
import { Button } from "@/ui/Button.tsx";
import { ErrorNote } from "@/ui/ErrorNote.tsx";

import { noteRefusal } from "./bookingAnswers.ts";
import { todayIn } from "./bookingText.ts";
import { QuoteLink } from "./QuoteLink.tsx";
import type { FreeTimes } from "./useFreeTimes.ts";

const MUTED = "text-base text-muted-foreground";
/** The offer changed under the form: another try would get the same answer. */
const GONE: ReadonlySet<string> = new Set(["booking_closed", "studio_not_found"]);

/** As a `ref`: the element takes the focus of the button it replaced, unless the visitor is somewhere else by now. */
function takeFocus(element: HTMLElement | null): void {
  if (document.activeElement === document.body) {
    element?.focus();
  }
}

interface MoreDaysProps {
  slug: string;
  times: FreeTimes;
  timeZone: string;
  /** How many days with free times are on the page, at most. */
  shownDays: number;
  onMoreDays: () => void;
  onRetry: () => void;
}

/** What is said over the button: why the times could not be read, or that there are none so far. */
function TimesNote({
  times: { days, failure, until },
  timeZone,
}: Pick<MoreDaysProps, "timeZone" | "times">): ReactElement {
  if (failure !== undefined) {
    return <ErrorNote>{failure === "too_many_requests" ? m.book_slots_too_many() : m.book_slots_failed()}</ErrorNote>;
  }
  return (
    <output className={MUTED}>
      {until !== undefined && days.size === 0
        ? m.book_slots_none_until({ date: dayTitle(until, todayIn(timeZone)) })
        : undefined}
    </output>
  );
}

/** After the days: more of them, that there are none so far or no more, or why they could not be read. */
function MoreDays({ slug, times, timeZone, shownDays, onMoreDays, onRetry }: MoreDaysProps): ReactElement {
  // The read that a press asked for: a later one, after a time was taken, is not the button's to answer.
  const [askedRead, setAskedRead] = useState<number>();
  const { days, isLoading, isEverything, failure, until, reads } = times;
  const isRetry = failure !== undefined || until === undefined;
  const press = useCallback(() => {
    setAskedRead(isRetry ? reads + 1 : reads);
    if (isRetry) {
      onRetry();
    } else {
      onMoreDays();
    }
  }, [isRetry, onMoreDays, onRetry, reads]);
  if (failure !== undefined && GONE.has(failure)) {
    return <ErrorNote>{noteRefusal(failure)}</ErrorNote>;
  }
  if (until === undefined && failure === undefined && askedRead === undefined) {
    return <output className={MUTED}>{m.common_loading()}</output>;
  }
  if (isEverything && days.size <= shownDays && failure === undefined && !isLoading) {
    // In place of the button that was pressed, so it takes the focus; nobody asked when it is there from the start.
    return (
      <div className="flex flex-col items-start gap-4">
        <p ref={askedRead === reads ? takeFocus : undefined} tabIndex={-1} className={MUTED}>
          {days.size === 0 ? m.book_slots_none() : m.book_slots_no_more()}
        </p>
        {days.size === 0 ? <QuoteLink slug={slug} /> : undefined}
      </div>
    );
  }
  // One button for all of it, so that the focus stays where it was pressed.
  return (
    <div className="flex flex-col items-start gap-4">
      <TimesNote times={times} timeZone={timeZone} />
      <Button isPending={isLoading} onPress={press}>
        {isRetry ? m.common_retry() : m.book_more_days()}
      </Button>
    </div>
  );
}

export { MoreDays };
