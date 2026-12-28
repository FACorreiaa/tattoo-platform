import type { ReactElement } from "react";
import { useEffect, useRef } from "react";

import { m } from "@/paraglide/messages.js";
import { Button } from "@/ui/Button.tsx";
import { ErrorNote } from "@/ui/ErrorNote.tsx";

import { FormBody } from "./FormBody.tsx";
import type { SessionFormProps } from "./useSessionForm.ts";
import { useSessionForm } from "./useSessionForm.ts";

const NEWS_ID = "session-form-news";
const PROBLEM = '[aria-invalid="true"], [data-needs-answer]';

/** The form a studio asks for before a session: folded to one button until it is wanted, and again once it is sent. */
function SessionForm(props: SessionFormProps): ReactElement {
  const root = useRef<HTMLElement>(null);
  const form = useSessionForm(props);
  const { stage, isSent, moves, open } = form;
  const seen = useRef(moves);
  useEffect(() => {
    if (seen.current !== moves) {
      seen.current = moves;
      const problem = root.current?.querySelector<HTMLElement>(PROBLEM);
      (problem ?? root.current?.querySelector<HTMLElement>("h2"))?.focus();
    }
  }, [moves]);
  return (
    <section ref={root} aria-labelledby="session-form" className="flex max-w-(--container-prose) flex-col gap-4">
      <h2
        id="session-form"
        tabIndex={-1}
        aria-describedby={stage.kind === "folded" ? NEWS_ID : undefined}
        className="text-xl font-semibold"
      >
        {m.form_title()}
      </h2>
      {stage.kind === "folded" ? (
        <>
          <p id={NEWS_ID} className="text-base">
            {isSent ? m.form_sent() : m.form_lead()}
          </p>
          <Button variant={isSent ? "ghost" : "primary"} className="self-start" onPress={open}>
            {isSent ? m.form_change() : m.form_open()}
          </Button>
        </>
      ) : undefined}
      {stage.kind === "loading" ? <output className="text-base">{m.common_loading()}</output> : undefined}
      {stage.kind === "closed" ? <ErrorNote>{m.form_error_closed()}</ErrorNote> : undefined}
      {stage.kind === "missing" ? (
        <>
          <ErrorNote>{m.form_missing()}</ErrorNote>
          <Button className="self-start" onPress={open}>
            {m.common_retry()}
          </Button>
        </>
      ) : undefined}
      {stage.kind === "open" ? <FormBody form={stage.form} answers={stage.answers} state={form} /> : undefined}
    </section>
  );
}

export type { SessionFormProps };
export { SessionForm };
