import { useEffect } from "react";

import type { DeclineCode } from "./decline.ts";
import type { FormOnPage } from "./formOnPage.ts";
import { beginSend, draftOnPage, endSend, nextForm, useIsSending, useOnPage } from "./formOnPage.ts";
import type { IntakeFormProps, IntakeFormState } from "./formState.ts";
import { loadSendIntake, sendIntake } from "./loadSendIntake.ts";
import { heldBackBy } from "./references.ts";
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
  extends
    Pick<IntakeFormProps, "intake" | "onGone" | "refreshRules" | "slug">,
    Pick<IntakeFormState, "client" | "guest"> {
  place: FormPlace;
  work: IntakeWork;
  refusals: Refusals;
  /** The studio's rules say no to it. */
  decline: (code: DeclineCode) => void;
}

/** Sending the draft. What was sent is in `useSent`: this page may have been remounted by then. */
function useSend(options: UseSendOptions): SendState {
  const { slug, place, intake, refreshRules, work, client, guest, refusals } = options;
  const { store, session, uploads } = work;
  const { visit } = place;
  const refused: FormOnPage["refused"] = (outcome) => {
    if (outcome.kind === "gone") {
      options.onGone();
    } else if (outcome.kind === "declined") {
      options.decline(outcome.code);
    } else {
      refusals.refuse(outcome.refusal);
      place.backTo(outcome.refusal.screen);
    }
  };
  const known = client !== undefined;
  const deps = { visit, slug, draft: store, session, uploads, intake, known, guest, refreshRules };
  useOnPage(visit, { deps, refused });
  useEffect(() => {
    // In time for "Enviar", and out of the way of the first screen.
    void loadSendIntake();
  }, []);
  const run = async (): Promise<void> => {
    const answers = store.current();
    const references = uploads.items.map(({ preview: _preview, ...image }) => image);
    const outcome = await sendIntake(answers, deps).finally(() => {
      endSend(visit);
    });
    if (outcome.kind === "sent") {
      const { already, replyDays } = outcome;
      keepSent(
        visit,
        already ? { already, missed: 0, replyDays } : { already, replyDays, shown: { answers, references, client } },
      );
      draftOnPage(visit, store).clear();
    } else {
      const form = await nextForm(visit);
      form.refused(outcome);
    }
  };
  const send = (): void => {
    const note = heldBackBy(uploads.items);
    if (store.isSentElsewhere()) {
      uploads.arrived();
    } else if (note !== undefined) {
      refusals.refuse({ screen: "summary", errors: {}, note });
    } else if (beginSend(visit)) {
      refusals.forget();
      void run();
    }
  };
  return { isSending: useIsSending(visit), send };
}

export type { SendState };
export { useSend };
