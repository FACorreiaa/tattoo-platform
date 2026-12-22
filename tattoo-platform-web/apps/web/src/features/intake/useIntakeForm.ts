import { useCallback } from "react";

import type { AnswersPatch } from "./answers.ts";
import type { IntakeFormProps, IntakeFormState } from "./formState.ts";
import { judgeOf } from "./judge.ts";
import { useDecline } from "./useDecline.ts";
import { useFormPlace } from "./useFormPlace.ts";
import { useIntakeWork } from "./useIntakeWork.ts";
import { refusedOn, useRefusals } from "./useRefusals.ts";
import { useScreen } from "./useScreen.ts";
import { useSend } from "./useSend.ts";

/** The whole form: its draft, session and images, where the visitor is in it, and what its buttons do. */
function useIntakeForm({ slug, intake, visitor, refreshRules, onGone }: IntakeFormProps): IntakeFormState {
  const place = useFormPlace();
  const work = useIntakeWork(slug, place.visit, intake.replyDays);
  const { store, uploads, sent } = work;
  const client = visitor.known && !store.draft.notKnown ? visitor : undefined;
  const judge = judgeOf(store.draft, intake, client !== undefined);
  const { screen, before, advance, back, edit } = useScreen(place, judge.isDone, sent !== undefined);
  const refusals = useRefusals();
  const no = useDecline(place);
  const { isSending, send } = useSend({
    slug,
    place,
    intake,
    refreshRules,
    work,
    client,
    refusals,
    decline: no.decline,
    onGone,
  });
  const { update } = store;
  const { answer } = refusals;
  const { forget } = no;
  const change = useCallback(
    (patch: AnswersPatch) => {
      update(patch);
      answer(patch);
      forget();
    },
    [answer, forget, update],
  );
  const submit = (): void => {
    const declined = screen === "summary" ? undefined : judge.decline(screen);
    if (screen === "summary") {
      send();
    } else if (declined !== undefined) {
      no.decline(declined);
    } else if (judge.isDone(screen)) {
      refusals.forget();
      advance();
    } else {
      refusals.refuse({ screen, errors: judge.problems(screen) });
    }
  };
  return {
    answers: store.draft,
    client,
    uploads,
    screen,
    before,
    back,
    edit,
    ...refusedOn(screen, refusals),
    declined: no.declined,
    sent,
    isSending,
    refusals: refusals.refusals,
    change,
    submit,
    changeAnswer: no.changeAnswer,
  };
}

export { useIntakeForm };
