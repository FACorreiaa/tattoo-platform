import type { ReactElement } from "react";
import { useEffect, useRef } from "react";

import { useDocumentTitle } from "@/lib/useDocumentTitle.ts";
import { m } from "@/paraglide/messages.js";
import { Button } from "@/ui/Button.tsx";
import { ErrorNote } from "@/ui/ErrorNote.tsx";
import { PAGE_TITLE } from "@/ui/typography.ts";

import type { CancelAnswer, LinkAnswer } from "./appointmentApi.ts";
import { CancelPart } from "./CancelPart.tsx";
import { FormPart } from "./FormPart.tsx";
import { SessionFacts } from "./SessionFacts.tsx";

type Appointment = Extract<LinkAnswer, { kind: "open" }>["appointment"];
type View = Appointment["status"] | Exclude<LinkAnswer["kind"], "open"> | "past";

/** What the page says, by how the session stands: a title, and what it means for the client. */
const WORDS: Readonly<Record<View, readonly [title: () => string, body: () => string]>> = {
  requested: [m.manage_requested_title, m.manage_requested_body],
  confirmed: [m.manage_confirmed_title, m.manage_confirmed_body],
  // Confirmed, and over: the studio has not said how it went.
  past: [m.manage_past_title, m.manage_past_body],
  declined: [m.manage_declined_title, m.manage_declined_body],
  expired: [m.manage_expired_title, m.manage_expired_body],
  cancelled: [m.manage_cancelled_title, m.manage_cancelled_body],
  completed: [m.manage_completed_title, m.manage_completed_body],
  no_show: [m.manage_no_show_title, m.manage_no_show_body],
  missing: [m.manage_missing_title, m.manage_missing_body],
  failed: [m.manage_failed_title, m.page_failed_body],
};

/** The session was held, or its time has passed: what is left to say is how to look after the tattoo. */
const ENDED: ReadonlySet<View> = new Set(["past", "completed"]);

function viewOf(answer: LinkAnswer): View {
  if (answer.kind !== "open") {
    return answer.kind;
  }
  const { status, endsAt } = answer.appointment;
  return status === "confirmed" && Date.parse(endsAt) <= Date.now() ? "past" : status;
}

interface LinkedSessionProps {
  slug: string;
  token: string;
  answer: LinkAnswer;
  /** It was asked to be cancelled too late. */
  isOver: boolean;
  onCancel: () => Promise<CancelAnswer>;
  onRetry: () => void;
}

/** What a private link opens: the session as it stands, or why there is none. */
function LinkedSession({ slug, token, answer, isOver, onCancel, onRetry }: LinkedSessionProps): ReactElement {
  const appointment = answer.kind === "open" ? answer.appointment : undefined;
  const view = viewOf(answer);
  const [titleOf, bodyOf] = WORDS[view];
  const title = titleOf();
  useDocumentTitle(title);
  const heading = useRef<HTMLHeadingElement>(null);
  // Too late to cancel is news too, also when the session still stands as it did.
  const news = `${view} ${String(isOver)}`;
  const seen = useRef(news);
  // To the news, once the button that made it is gone; not when the page opens.
  useEffect(() => {
    if (seen.current !== news) {
      seen.current = news;
      heading.current?.focus();
    }
  }, [news]);
  return (
    <div className="flex flex-col gap-8">
      <div className="flex flex-col gap-4">
        <h1 ref={heading} tabIndex={-1} className={PAGE_TITLE}>
          {title}
        </h1>
        <p className="text-base text-muted-foreground">{bodyOf()}</p>
        {isOver ? <ErrorNote>{m.manage_cancel_over()}</ErrorNote> : undefined}
      </div>
      {appointment === undefined ? undefined : <SessionFacts appointment={appointment} hasEnded={ENDED.has(view)} />}
      {appointment === undefined || appointment.form === "closed" ? undefined : (
        <FormPart slug={slug} token={token} isSent={appointment.form === "submitted"} />
      )}
      {appointment?.canCancel === true ? (
        <CancelPart isRequest={appointment.status === "requested"} onCancel={onCancel} />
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
