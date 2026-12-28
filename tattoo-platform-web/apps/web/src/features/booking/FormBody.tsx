import type { ReactElement, SubmitEvent } from "react";
import { useCallback, useMemo } from "react";

import { m } from "@/paraglide/messages.js";
import { Button } from "@/ui/Button.tsx";
import { ChipGroup } from "@/ui/ChipGroup.tsx";

import { AcceptPolicies } from "./AcceptPolicies.tsx";
import { FocusNote } from "./FocusNote.tsx";
import type { FormAnswers } from "./formAnswers.ts";
import type { PublicForm } from "./formApi.ts";
import { FormFields } from "./FormFields.tsx";
import type { SessionFormState } from "./useSessionForm.ts";

interface FormBodyProps {
  form: PublicForm;
  answers: FormAnswers;
  state: Pick<SessionFormState, "change" | "errors" | "isSending" | "problem" | "submit">;
}

/** Whether they are of age first: only then the rest, and nothing is sent of who is not. The studio keeps what they sent before. */
function FormBody({ form, answers, state }: FormBodyProps): ReactElement {
  const { errors, problem, isSending, change, submit } = state;
  const ages = useMemo(
    () => [
      { value: "yes" as const, label: m.form_yes() },
      { value: "no" as const, label: m.form_no() },
    ],
    [],
  );
  const changeAdult = useCallback(
    (adult: FormAnswers["adult"]) => {
      change({ adult });
    },
    [change],
  );
  const send = useCallback(
    (event: SubmitEvent<HTMLFormElement>) => {
      event.preventDefault();
      submit();
    },
    [submit],
  );
  return (
    <form noValidate className="flex flex-col gap-6" onSubmit={send}>
      <ChipGroup label={m.form_adult_label()} value={answers.adult} onChange={changeAdult} options={ages} />
      <div aria-live="polite" className="empty:hidden">
        {answers.adult === "no" ? (
          <p className="text-base">{form.submittedAt === undefined ? m.form_minor() : m.form_minor_sent()}</p>
        ) : undefined}
      </div>
      {answers.adult === "yes" ? (
        <>
          <FormFields answers={answers} errors={errors} onChange={change} />
          <AcceptPolicies form={form} accepted={answers.accepted} error={errors.accepted} onChange={change} />
          {problem === undefined ? undefined : <FocusNote>{problem}</FocusNote>}
          <Button type="submit" variant="primary" className="self-start" isPending={isSending}>
            {m.form_submit()}
          </Button>
        </>
      ) : undefined}
    </form>
  );
}

export { FormBody };
