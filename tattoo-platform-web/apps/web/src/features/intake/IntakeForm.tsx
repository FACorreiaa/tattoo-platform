import type { ReactElement } from "react";
import { useRef } from "react";

import { DeclineScreen } from "./DeclineScreen.tsx";
import type { IntakeFormProps, IntakeFormState } from "./formState.ts";
import { declineReason, titleOf } from "./labels.ts";
import { StepFrame } from "./StepFrame.tsx";
import { Confirmation, Summary } from "./steps/Summary.tsx";
import { STEP_SCREENS } from "./stepScreens.ts";
import { useFocusOn } from "./useFocusOn.ts";
import { useIntakeForm } from "./useIntakeForm.ts";

/** What is said above the buttons, first what stopped the visitor now: focus goes to it. Images that were lost are said on their own step, by the images. */
function notesOf({ note, screen, uploads: { lost } }: IntakeFormState): readonly string[] {
  return [note, screen === "idea" ? undefined : lost].filter((text) => text !== undefined);
}

/** What the visitor is looking at; it changes when they are taken somewhere, and focus follows. */
function viewOf({ sent, declined, screen, client, refusals }: IntakeFormState): string {
  if (sent !== undefined) {
    return "sent";
  }
  return declined ?? `${screen} ${client === undefined ? "new" : "known"} ${refusals}`;
}

interface CurrentScreenProps extends Pick<IntakeFormProps, "intake" | "slug"> {
  form: IntakeFormState;
}

function CurrentScreen({ slug, intake, form }: CurrentScreenProps): ReactElement {
  const { answers, client, declined, screen, sent, uploads, changeAnswer, submit, edit, change } = form;
  const { studioName, minSessionCents } = intake;
  if (sent !== undefined) {
    return <Confirmation slug={slug} intake={intake} uploads={uploads} sent={sent} />;
  }
  if (declined !== undefined) {
    return (
      <DeclineScreen
        slug={slug}
        studioName={studioName}
        reason={declineReason(declined, { zone: answers.zone, minSessionCents })}
        onChangeAnswer={changeAnswer}
      />
    );
  }
  const Step = screen === "summary" ? undefined : STEP_SCREENS[screen];
  return (
    <StepFrame
      studioName={form.guest === undefined ? studioName : `${studioName} · ${form.guest.name}`}
      steps={form.steps}
      screen={screen}
      title={titleOf(screen, client)}
      notes={notesOf(form)}
      isSending={form.isSending}
      styleChoice={form.styleChoice}
      onSubmit={submit}
      onBack={form.before === undefined ? undefined : form.back}
    >
      {Step === undefined ? (
        <Summary
          intake={intake}
          answers={answers}
          uploads={uploads}
          client={client}
          isSending={form.isSending}
          onEdit={edit}
        />
      ) : (
        <Step
          slug={slug}
          intake={intake}
          answers={answers}
          uploads={uploads}
          client={client}
          errors={form.errors}
          isSending={form.isSending}
          onChange={change}
        />
      )}
    </StepFrame>
  );
}

/** The form, from the first question to the confirmation. */
function IntakeForm({ slug, intake, visitor, refreshRules, onGone }: IntakeFormProps): ReactElement {
  const form = useIntakeForm({ slug, intake, visitor, refreshRules, onGone });
  const root = useRef<HTMLDivElement>(null);
  const isLost = form.screen === "idea" && form.uploads.lost !== undefined;
  const isRefused = form.note !== undefined || Object.keys(form.errors).length > 0;
  useFocusOn(root, viewOf(form), isRefused || isLost);
  return (
    <div ref={root} className="flex flex-col gap-8">
      <CurrentScreen slug={slug} intake={intake} form={form} />
    </div>
  );
}

export { IntakeForm };
