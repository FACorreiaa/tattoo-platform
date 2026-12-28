import { useCallback } from "react";

import type { IntakeFormProps, IntakeFormState } from "./formState.ts";
import { judgeOf } from "./judge.ts";
import type { Decline } from "./useDecline.ts";
import { useDecline } from "./useDecline.ts";
import { useFormPlace } from "./useFormPlace.ts";
import type { IntakeWork } from "./useIntakeWork.ts";
import { useIntakeWork } from "./useIntakeWork.ts";
import type { Refusals } from "./useRefusals.ts";
import { refusedOn, useRefusals } from "./useRefusals.ts";
import { useScreen } from "./useScreen.ts";
import { useSend } from "./useSend.ts";
import { useStyleChoice } from "./useStyleChoice.ts";

/** An answer: kept in the draft, and what was refused about it is let go of. */
function useChange(
  { update }: IntakeWork["store"],
  { answer }: Refusals,
  { forget }: Pick<Decline, "forget">,
): IntakeFormState["change"] {
  return useCallback<IntakeFormState["change"]>(
    (patch) => {
      update(patch);
      answer(patch);
      forget();
    },
    [answer, forget, update],
  );
}

/** The whole form: its draft, session and images, where the visitor is in it, and what its buttons do. */
function useIntakeForm({ slug, intake, visitor, refreshRules, onGone }: IntakeFormProps): IntakeFormState {
  const place = useFormPlace(slug, intake.styles.length > 0);
  const guest = intake.guests.find(({ id }) => id === place.artist);
  const work = useIntakeWork(slug, place.visit, intake);
  const { store, uploads, sent } = work;
  const client = visitor.known && !store.draft.notKnown ? visitor : undefined;
  const judge = judgeOf(store.draft, intake, client !== undefined);
  const moves = useScreen(place, judge.isDone, sent !== undefined);
  const { screen } = moves;
  const refusals = useRefusals();
  const no = useDecline(place);
  const { isSending, send } = useSend({
    slug,
    place,
    intake,
    refreshRules,
    work,
    client,
    guest,
    refusals,
    decline: no.decline,
    onGone,
  });
  const change = useChange(store, refusals, no);
  const { styleChoice, edit } = useStyleChoice({ answers: store.draft, change }, intake.styles, moves);
  const submit = (): void => {
    const declined = screen === "summary" ? undefined : judge.decline(screen);
    if (screen === "summary") {
      send();
    } else if (declined !== undefined) {
      no.decline(declined);
    } else if (judge.isDone(screen)) {
      refusals.forget();
      moves.advance();
    } else {
      refusals.refuse({ screen, errors: judge.problems(screen) });
    }
  };
  return {
    answers: store.draft,
    client,
    guest,
    uploads,
    steps: moves.steps,
    screen,
    before: moves.before,
    back: moves.back,
    edit,
    styleChoice,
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
