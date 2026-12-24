import type { ReactElement } from "react";
import { lazy, Suspense, useEffect, useRef } from "react";

import { useDocumentTitle } from "@/lib/useDocumentTitle.ts";
import { m } from "@/paraglide/messages.js";
import { Button } from "@/ui/Button.tsx";
import { ErrorNote } from "@/ui/ErrorNote.tsx";
import { PAGE_TITLE } from "@/ui/typography.ts";

import type { CancelAnswer, LinkAnswer } from "./appointmentApi.ts";
import { SessionFacts } from "./SessionFacts.tsx";

// Only for a session that can still be cancelled, and after how it stands is on the screen.
const CancelBooking = lazy(async () => {
  const module = await import("./CancelBooking.tsx");
  return { default: module.CancelBooking };
});

type View = Exclude<LinkAnswer["kind"], "open"> | Extract<LinkAnswer, { kind: "open" }>["appointment"]["status"];

/** What the page says, by how the session stands: a title, and what it means for the client. */
const WORDS: Readonly<Record<View, readonly [title: () => string, body: () => string]>> = {
  requested: [m.manage_requested_title, m.manage_requested_body],
  confirmed: [m.manage_confirmed_title, m.manage_confirmed_body],
  declined: [m.manage_declined_title, m.manage_declined_body],
  expired: [m.manage_expired_title, m.manage_expired_body],
  cancelled: [m.manage_cancelled_title, m.manage_cancelled_body],
  completed: [m.manage_completed_title, m.manage_completed_body],
  no_show: [m.manage_no_show_title, m.manage_no_show_body],
  missing: [m.manage_missing_title, m.manage_missing_body],
  failed: [m.manage_failed_title, m.page_failed_body],
};

interface LinkedSessionProps {
  answer: LinkAnswer;
  /** It was asked to be cancelled too late. */
  isOver: boolean;
  onCancel: () => Promise<CancelAnswer>;
  onRetry: () => void;
}

/** What a private link opens: the session as it stands, or why there is none. */
function LinkedSession({ answer, isOver, onCancel, onRetry }: LinkedSessionProps): ReactElement {
  const appointment = answer.kind === "open" ? answer.appointment : undefined;
  const view = answer.kind === "open" ? answer.appointment.status : answer.kind;
  const [titleOf, bodyOf] = WORDS[view];
  const title = titleOf();
  useDocumentTitle(title);
  const heading = useRef<HTMLHeadingElement>(null);
  const seen = useRef(view);
  // To the news, once the button that made it is gone; not when the page opens.
  useEffect(() => {
    if (seen.current !== view) {
      seen.current = view;
      heading.current?.focus();
    }
  }, [view]);
  return (
    <div className="flex flex-col gap-8">
      <div className="flex flex-col gap-4">
        <h1 ref={heading} tabIndex={-1} className={PAGE_TITLE}>
          {title}
        </h1>
        <p className="text-base text-muted-foreground">{bodyOf()}</p>
        {isOver ? <ErrorNote>{m.manage_cancel_over()}</ErrorNote> : undefined}
      </div>
      {appointment === undefined ? undefined : <SessionFacts appointment={appointment} />}
      {appointment?.canCancel === true ? (
        <Suspense>
          <CancelBooking isRequest={appointment.status === "requested"} onCancel={onCancel} />
        </Suspense>
      ) : undefined}
      {answer.kind === "failed" ? (
        <Button variant="primary" className="self-start" onPress={onRetry}>
          {m.common_retry()}
        </Button>
      ) : undefined}
    </div>
  );
}

export { LinkedSession };
