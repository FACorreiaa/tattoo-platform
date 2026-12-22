import { useState } from "react";

import type { Visitor } from "@/features/visitor/useVisitor.ts";
import { useSingleFlight } from "@/lib/useSingleFlight.ts";
import { m } from "@/paraglide/messages.js";

import type { IntakeAnswers } from "./answers.ts";
import type { SendOutcome } from "./sendIntake.ts";
import { sendIntake } from "./sendIntake.ts";
import type { IntakeFormProps } from "./useIntakeForm.ts";
import type { IntakeWork } from "./useIntakeWork.ts";
import type { Refusals } from "./useRefusals.ts";

/** What was sent, for the confirmation: the draft itself is gone by then. */
interface SentIntake {
  answers: IntakeAnswers;
  client: Visitor | undefined;
  /** An earlier submit had arrived: what is in `answers` may have changed since. */
  already: boolean;
  /** The images added after it arrived, which did not go with it. */
  missed: number;
  replyDays: number | undefined;
}

interface SendState {
  sent: SentIntake | undefined;
  isSending: boolean;
  /** "Enviar": once at a time, and not while an image is on its way or did not arrive. */
  send: () => void;
}

interface UseSendOptions extends Pick<IntakeFormProps, "intake" | "refreshRules" | "slug"> {
  work: IntakeWork;
  client: Visitor | undefined;
  refusals: Refusals;
  /** Anything but sent: where to take the visitor. */
  onRefused: (outcome: Exclude<SendOutcome, { kind: "sent" }>) => void;
}

/** Why the images hold the submit back, while they do. */
function imagesProblem({ items }: IntakeWork["uploads"]): string | undefined {
  if (items.some(({ state }) => state === "uploading")) {
    return m.intake_refs_wait();
  }
  return items.some(({ state }) => state === "failed") ? m.intake_refs_failed() : undefined;
}

/** Sending the draft, and what is left on the page once it is sent. */
function useSend({ slug, intake, refreshRules, work, client, refusals, onRefused }: UseSendOptions): SendState {
  const { store, session, uploads } = work;
  const [sent, setSent] = useState<SentIntake>();
  const [isSending, setIsSending] = useState(false);
  const flight = useSingleFlight();
  const run = async (): Promise<void> => {
    const { draft } = store;
    const known = client !== undefined;
    setIsSending(true);
    const outcome = await sendIntake({ slug, draft: store, session, uploads, intake, known, refreshRules });
    flight.end();
    setIsSending(false);
    if (outcome.kind === "sent") {
      setSent({ answers: draft, client, already: outcome.already, missed: 0, replyDays: outcome.replyDays });
      store.clear();
    } else {
      onRefused(outcome);
    }
  };
  const send = (): void => {
    const note = imagesProblem(uploads);
    if (note !== undefined) {
      refusals.refuse({ screen: "summary", errors: {}, note });
    } else if (flight.begin()) {
      refusals.forget();
      void run();
    }
  };
  const { missed } = uploads;
  // An upload can find out that an earlier submit had arrived, too.
  const arrived =
    missed === undefined
      ? undefined
      : { answers: store.draft, client, already: true, missed, replyDays: intake.replyDays };
  return { sent: arrived ?? sent, isSending, send };
}

export type { SendState, SentIntake };
export { useSend };
