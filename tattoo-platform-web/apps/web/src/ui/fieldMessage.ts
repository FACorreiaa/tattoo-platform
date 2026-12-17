import { useId } from "react";

interface FieldMessageIds {
  /** The control's id, for the label's `htmlFor`. */
  control: string;
  /** The id of whichever message is shown, for `aria-describedby`; undefined when there is none. */
  describedBy: string | undefined;
  error: string;
  description: string;
}

/** Ids for a field's control and its message: the error while there is one, else the help text. */
function useFieldMessageIds(error: string | undefined, description: string | undefined): FieldMessageIds {
  const base = useId();
  const ids = { control: `${base}-control`, error: `${base}-error`, description: `${base}-description` };
  if (error !== undefined) {
    return { ...ids, describedBy: ids.error };
  }
  return { ...ids, describedBy: description === undefined ? undefined : ids.description };
}

/** An `error` of "" means none, as callers clear it by emptying the string. */
function errorText(error: string | undefined): string | undefined {
  return error === "" ? undefined : error;
}

export type { FieldMessageIds };
export { errorText, useFieldMessageIds };
