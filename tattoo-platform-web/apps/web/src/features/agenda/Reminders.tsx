import { useNavigate } from "@tanstack/react-router";
import type { ReactElement } from "react";
import { useCallback, useEffect, useMemo, useRef } from "react";

import { formatNumber, plural } from "@/features/vip/vipFormat.ts";
import { LatePart } from "@/features/visitor/LatePart.tsx";
import { m } from "@/paraglide/messages.js";
import { Button } from "@/ui/Button.tsx";

import { SkeletonRows } from "./AgendaRow.tsx";
import { agendaSearch, useAgendaSearch } from "./agendaSearch.ts";
import type { ReminderQueue } from "./ReminderQueue.tsx";

/** As the queue itself says while its cards are on their way. */
const ON_ITS_WAY = <SkeletonRows />;

async function loadQueue(): Promise<typeof ReminderQueue> {
  const module = await import("./ReminderQueue.tsx");
  return module.ReminderQueue;
}

function focusPageTitle(): void {
  document.querySelector<HTMLElement>("h1")?.focus();
}

/** As a `ref`: a button that goes while it has the focus leaves it to the page's title. */
function leaveFocusToTitle(button: HTMLButtonElement): () => void {
  return () => {
    if (document.activeElement === button) {
      // Once it is gone: StrictMode calls this with the button still there.
      queueMicrotask(() => {
        if (!button.isConnected) {
          focusPageTitle();
        }
      });
    }
  };
}

interface RemindersProps {
  studioSlug: string;
  /** How many the studio has to send by hand, whichever artist or week is shown. */
  count: number;
  /** The day it is in the studio. */
  today: string;
}

/**
 * How many reminders wait for staff to send them, and their queue, open or closed as the address says. The queue
 * stands apart from the line, which goes with the last of them: what the queue ends with is still being read then.
 */
function Reminders({ studioSlug, count, today }: RemindersProps): ReactElement | undefined {
  const queue = useMemo(() => ({ studioSlug, today }), [studioSlug, today]);
  const { week, artist, reminders } = useAgendaSearch();
  const navigate = useNavigate();
  // oxlint-disable-next-line unicorn/no-null -- as `useRef` types an element
  const heading = useRef<HTMLHeadingElement>(null);
  // oxlint-disable-next-line unicorn/no-null -- as above
  const section = useRef<HTMLElement>(null);
  const isOpen = reminders !== undefined;
  const wasOpen = useRef(isOpen);
  useEffect(() => {
    if (wasOpen.current && !isOpen) {
      const button = section.current?.querySelector("button");
      if (button) {
        button.focus();
      } else {
        focusPageTitle();
      }
    }
    wasOpen.current = isOpen;
  }, [isOpen]);
  const open = useCallback(() => {
    // The button goes; what the queue is comes before its first card.
    heading.current?.focus();
    void navigate({ to: "/app/agenda", search: agendaSearch({ week, artist, reminders: "open" }), resetScroll: false });
  }, [artist, navigate, week]);
  const close = useCallback(() => {
    void navigate({ to: "/app/agenda", search: agendaSearch({ week, artist }), resetScroll: false });
  }, [artist, navigate, week]);
  if (count === 0 && !isOpen) {
    return undefined;
  }
  return (
    <section ref={section} aria-label={m.reminders_send()} className="flex flex-col items-start gap-4">
      {count === 0 ? undefined : (
        <div className="flex flex-col gap-2">
          <h2 ref={heading} tabIndex={-1} className="text-xl font-semibold">
            {plural(
              count,
              () => m.reminders_count_one({ count: formatNumber(count) }),
              () => m.reminders_count_other({ count: formatNumber(count) }),
            )}
          </h2>
          <p className="max-w-(--container-prose) text-base text-muted-foreground">{m.reminders_lead()}</p>
        </div>
      )}
      {isOpen ? (
        <>
          <div className="w-full">
            <LatePart load={loadQueue} props={queue} missing={m.reminders_failed()} waiting={ON_ITS_WAY} />
          </div>
          <Button onPress={close}>{m.common_close()}</Button>
        </>
      ) : (
        <Button
          ref={leaveFocusToTitle}
          variant="secondary"
          className="max-w-full py-1 whitespace-normal"
          onPress={open}
        >
          {m.reminders_send()}
        </Button>
      )}
    </section>
  );
}

export { Reminders };
