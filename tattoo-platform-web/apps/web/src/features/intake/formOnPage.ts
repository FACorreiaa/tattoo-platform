import { useEffect } from "react";

import type { SendDeps, SendOutcome } from "./sendIntake.ts";

/** The form as it is on the page now. */
interface FormOnPage {
  /** What it works with: another one has its own copy of the draft and the rules. */
  deps: SendDeps;
  /** Tells the visitor that the request was not sent, and why. */
  refused: (outcome: Exclude<SendOutcome, { kind: "sent" }>) => void;
}

/**
 * The form on the page, by its visit (`useFormPlace`). A change of language puts another in the place of the one
 * that sent the request, and the answer has to be told by the one the visitor sees.
 */
const forms = new Map<string, FormOnPage>();
const waiting = new Map<string, ((form: FormOnPage) => void)[]>();

/** Makes `form` the one on the page in `visit`, for as long as it is there. */
function useOnPage(visit: string, form: FormOnPage): void {
  // On every render, so that it is never an earlier one's.
  useEffect(() => {
    forms.set(visit, form);
    for (const tell of waiting.get(visit) ?? []) {
      tell(form);
    }
    waiting.delete(visit);
    return () => {
      forms.delete(visit);
    };
  });
}

/** The form on the page in `visit`; undefined while there is none. */
function formNow(visit: string): FormOnPage | undefined {
  return forms.get(visit);
}

/** The form on the page in `visit`, or the next one there: it is still opening, or the visitor left and may return. */
function nextForm(visit: string): Promise<FormOnPage> {
  const form = forms.get(visit);
  if (form !== undefined) {
    return Promise.resolve(form);
  }
  // oxlint-disable-next-line promise/avoid-new -- settled by the form that comes next
  return new Promise((resolve) => {
    waiting.set(visit, [...(waiting.get(visit) ?? []), resolve]);
  });
}

export type { FormOnPage };
export { formNow, nextForm, useOnPage };
