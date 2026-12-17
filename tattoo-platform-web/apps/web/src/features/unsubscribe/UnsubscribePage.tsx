import type { ReactElement, ReactNode } from "react";
import { useCallback, useEffect, useRef, useState } from "react";

import { LocaleSwitcher } from "@/features/i18n/LocaleSwitcher.tsx";
import { useDocumentTitle } from "@/lib/useDocumentTitle.ts";
import { m } from "@/paraglide/messages.js";
import { Button } from "@/ui/Button.tsx";
import { CenteredPage } from "@/ui/CenteredPage.tsx";
import { ErrorNote } from "@/ui/ErrorNote.tsx";
import { PAGE_TITLE } from "@/ui/typography.ts";

import type { LinkAnswer, UnsubscribeState } from "./unsubscribeLink.ts";
import { readLink, unsubscribe } from "./unsubscribeLink.ts";

type Step =
  | { kind: "loading" }
  | { kind: "ready"; state: UnsubscribeState }
  | { kind: "done"; state: UnsubscribeState }
  | { kind: "invalid" }
  | { kind: "failed" };

function stepOf(answer: LinkAnswer): Step {
  if ("failed" in answer) {
    return { kind: "failed" };
  }
  if (!answer.found) {
    return { kind: "invalid" };
  }
  return answer.state.done ? { kind: "done", state: answer.state } : { kind: "ready", state: answer.state };
}

function titleOf(step: Step): string {
  if (step.kind === "ready") {
    const studio = step.state.studioName;
    return step.state.channel === "email"
      ? m.unsubscribe_question_email({ studio })
      : m.unsubscribe_question_whatsapp({ studio });
  }
  if (step.kind === "done") {
    const studio = step.state.studioName;
    return step.state.channel === "email"
      ? m.unsubscribe_done_email({ studio })
      : m.unsubscribe_done_whatsapp({ studio });
  }
  if (step.kind === "invalid") {
    return m.unsubscribe_invalid();
  }
  return step.kind === "failed" ? m.unsubscribe_failed_title() : m.unsubscribe_page_title();
}

function Message({ title, body, children }: { title: string; body?: string; children?: ReactNode }): ReactElement {
  return (
    <>
      <div className="flex flex-col gap-4">
        <h1 className={PAGE_TITLE}>{title}</h1>
        {body === undefined ? undefined : <p className="text-base text-muted-foreground">{body}</p>}
      </div>
      {children}
    </>
  );
}

/** Sends the withdrawal once: a second press while the first is on its way does nothing. */
function useUnsubscribe(token: string, onAnswer: (answer: LinkAnswer) => void): { send: () => void; pending: boolean } {
  const sending = useRef(false);
  const [pending, setPending] = useState(false);
  const send = useCallback(() => {
    if (sending.current) {
      return;
    }
    sending.current = true;
    setPending(true);
    const run = async (): Promise<void> => {
      const answer = await unsubscribe(token);
      sending.current = false;
      setPending(false);
      onAnswer(answer);
    };
    void run();
  }, [onAnswer, token]);
  return { send, pending };
}

/**
 * `/u/$token`, where a campaign email's unsubscribe link lands. Public, phone first, with no console
 * code and nothing of the studio but its name. Opening it only reads (`GET`), so a mail scanner that
 * follows the link unsubscribes no one; the button sends the one `POST`. The language is the visitor's.
 */
function UnsubscribePage({ token }: { token: string }): ReactElement {
  const [step, setStep] = useState<Step>({ kind: "loading" });
  const [sendFailed, setSendFailed] = useState(false);
  useEffect(() => {
    let live = true;
    const load = async (): Promise<void> => {
      const answer = await readLink(token);
      if (live) {
        setStep(stepOf(answer));
      }
    };
    void load();
    return () => {
      live = false;
    };
  }, [token]);
  const answered = useCallback((answer: LinkAnswer) => {
    setSendFailed("failed" in answer);
    if (!("failed" in answer)) {
      setStep(answer.found ? { kind: "done", state: answer.state } : { kind: "invalid" });
    }
  }, []);
  const { send, pending } = useUnsubscribe(token, answered);
  // Pressed on the page, so it is still mounted when the answer comes back.
  const retry = useCallback(() => {
    setStep({ kind: "loading" });
    const load = async (): Promise<void> => {
      setStep(stepOf(await readLink(token)));
    };
    void load();
  }, [token]);
  const title = titleOf(step);
  useDocumentTitle(title);
  return (
    <CenteredPage corner={LocaleSwitcher}>
      {step.kind === "loading" ? (
        <output className="text-lg text-muted-foreground">{m.common_loading()}</output>
      ) : undefined}
      {step.kind === "ready" ? (
        <Message title={title} body={m.unsubscribe_question_body()}>
          {sendFailed ? <ErrorNote>{m.unsubscribe_send_failed()}</ErrorNote> : undefined}
          <Button variant="primary" className="self-start" isPending={pending} onPress={send}>
            {m.unsubscribe_confirm()}
          </Button>
        </Message>
      ) : undefined}
      {step.kind === "done" ? <Message title={title} body={m.unsubscribe_done_body()} /> : undefined}
      {step.kind === "invalid" ? <Message title={title} body={m.unsubscribe_invalid_body()} /> : undefined}
      {step.kind === "failed" ? (
        <Message title={title} body={m.unsubscribe_failed_body()}>
          <Button variant="primary" className="self-start" onPress={retry}>
            {m.common_retry()}
          </Button>
        </Message>
      ) : undefined}
    </CenteredPage>
  );
}

export { UnsubscribePage };
