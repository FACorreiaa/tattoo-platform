import { useState } from "react";

import { useSingleFlight } from "@/lib/useSingleFlight.ts";
import { m } from "@/paraglide/messages.js";

import type { DeclineCode } from "./decline.ts";
import type { IntakeFormProps, IntakeFormState } from "./formState.ts";
import type { SendOutcome } from "./sendIntake.ts";
import { sendIntake } from "./sendIntake.ts";
import { keepSent } from "./sentIntakes.ts";
import type { FormPlace } from "./useFormPlace.ts";
import type { IntakeWork } from "./useIntakeWork.ts";
import type { Refusals } from "./useRefusals.ts";

interface SendState {
  isSending: boolean;
  /** "Enviar": once at a time, and not while an image is on its way or did not arrive. */
  send: () => void;
}

interface UseSendOptions
  extends Pick<IntakeFormProps, "intake" | "onGone" | "refreshRules" | "slug">, Pick<IntakeFormState, "client"> {
  place: FormPlace;
  work: IntakeWork;
  refusals: Refusals;
  /** The studio's rules say no to it. */
  decline: (code: DeclineCode) => void;
}

/** Why the images hold the submit back, while they do. */
function imagesProblem({ items }: IntakeWork["uploads"]): string | undefined {
  if (items.some(({ state }) => state === "uploading")) {
    return m.intake_refs_wait();
  }
  return items.some(({ state }) => state === "failed") ? m.intake_refs_failed() : undefined;
}

/** Sending the draft. What was sent is in `useSent`: this page may have been remounted by then. */
function useSend(options: UseSendOptions): SendState {
  const { slug, place, intake, refreshRules, work, client, refusals } = options;
  const { store, session, uploads } = work;
  const [isSending, setIsSending] = useState(false);
  const flight = useSingleFlight();
  const refused = (outcome: Exclude<SendOutcome, { kind: "sent" }>): void => {
    if (outcome.kind === "gone") {
      options.onGone();
    } else if (outcome.kind === "declined") {
      options.decline(outcome.code);
    } else {
      refusals.refuse(outcome.refusal);
      place.backTo(outcome.refusal.screen);
    }
  };
  const run = async (): Promise<void> => {
    const { draft: answers } = store;
    const references = uploads.items.map(({ preview: _preview, ...image }) => image);
    const known = client !== undefined;
    setIsSending(true);
    const outcome = await sendIntake({ slug, draft: store, session, uploads, intake, known, refreshRules });
    flight.end();
    setIsSending(false);
    if (outcome.kind === "sent") {
      const { already, replyDays } = outcome;
      keepSent(
        place.visit,
        already ? { already, missed: 0, replyDays } : { already, answers, references, client, replyDays },
      );
      store.clear();
    } else {
      refused(outcome);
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
  return { isSending, send };
}

export type { SendState };
export { useSend };
