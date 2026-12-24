import { useMutation } from "@tanstack/react-query";
import type { RefObject, SubmitEvent } from "react";
import { useCallback, useEffect, useRef, useState } from "react";

import { useRecheckWhenLost } from "@/features/campaigns/useRecheckWhenLost.ts";
import { codeOf, isStudioSwitch } from "@/lib/apiFailure.ts";
import { useSingleFlight } from "@/lib/useSingleFlight.ts";

import { agendaFailureMessage } from "./agendaQueries.ts";

/** What is wrong with a draft, by field, and, when nothing is, what to send. */
interface Checked<Errors, Input> {
  errors: Errors;
  input?: Input;
}

interface DraftFormOptions<Draft, Errors, Input, Saved> {
  /** What the form starts from; later values are not read. */
  start: Draft;
  check: (draft: Draft) => Checked<Errors, Input>;
  send: (input: Input) => Promise<Saved>;
  /** The refusals that are about a field, in words, on that field. */
  refused: (code: string | undefined) => Errors | undefined;
  /** Keeps what the API stored, and gives the draft to go on from; `sent` leaves the form as it was sent. */
  onSaved: (saved: Saved, sent: Draft) => Draft;
  /**
   * Called with every refusal and failure, whoever says it, and the draft as it was sent. The form waits for what it
   * gives back.
   */
  onFailed?: (error: Error, sent: Draft) => Promise<void> | void;
  /** `always` to fail without a connection, and not wait for one. */
  networkMode?: "always" | "online";
  /** What to say for a failure that `refused` and the agenda's own refusals do not explain. */
  failed: (error: unknown) => string;
}

/** Sets one field of a draft, whatever else is typed meanwhile. */
type ChangeField<Draft> = <Field extends keyof Draft>(field: Field, value: Draft[Field]) => void;

interface DraftForm<Draft, Errors, Saved> {
  draft: Draft;
  change: ChangeField<Draft>;
  /** Sets several at once. Fields shared by two forms take this: it fits any draft that has them. */
  patch: (fields: Partial<Draft>) => void;
  /** A new object after every save that was refused, here or by the API. */
  errors: Partial<Errors>;
  /** Why the save failed, when no field is at fault. */
  formError: string | undefined;
  /** Saved, and nothing typed since. */
  saved: boolean;
  /** What the API stored in the last save. */
  savedValue: Saved | undefined;
  isPending: boolean;
  /** The form's `onSubmit`. */
  submit: (event: SubmitEvent<HTMLFormElement>) => void;
  /** The element that holds the fields: focus goes to the first one at fault. */
  fieldsRef: RefObject<HTMLDivElement | null>;
}

/** The `onChange` of the control for `field`. */
function useSetField<Draft, Field extends keyof Draft>(
  change: ChangeField<Draft>,
  field: Field,
): (value: Draft[Field]) => void {
  return useCallback(
    (value: Draft[Field]) => {
      change(field, value);
    },
    [change, field],
  );
}

/** After a refused save, goes to the first field at fault. */
function useFocusFault(errors: object): RefObject<HTMLDivElement | null> {
  const fields = useRef<HTMLDivElement>(null);
  useEffect(() => {
    if (Object.keys(errors).length > 0) {
      fields.current?.querySelector<HTMLElement>("[aria-invalid=true]")?.focus();
    }
  }, [errors]);
  return fields;
}

/**
 * `next`, with what was typed since `sent` over it. A field that nobody touched takes what is stored: another tab
 * may have changed it, and the next save would send the old one back.
 */
function withTyped<Draft extends object>(next: Draft, sent: Draft, current: Draft): Draft {
  const before = new Map<string, unknown>(Object.entries(sent));
  const typed = Object.entries(current).filter(([field, value]) => value !== before.get(field));
  // `next` itself when there is none: that is how the form knows that it is saved.
  return typed.length === 0 ? next : { ...next, ...Object.fromEntries(typed) };
}

/**
 * What is typed in a form, checked here and then sent. It stays as typed when the save fails, and when it is
 * changed while a save is on its way.
 */
function useDraftForm<Draft extends object, Errors extends object, Input, Saved>(
  options: DraftFormOptions<Draft, Errors, Input, Saved>,
): DraftForm<Draft, Errors, Saved> {
  const { start, check, send, refused, onSaved, onFailed, networkMode = "online", failed } = options;
  const flight = useSingleFlight();
  const [draft, setDraft] = useState(start);
  const [errors, setErrors] = useState<Partial<Errors>>({});
  const [savedDraft, setSavedDraft] = useState<Draft>();
  const { data, error, isPending, mutate, reset } = useMutation({
    mutationFn: ({ input }: { input: Input; sent: Draft }) => send(input),
    onSuccess: (saved, { sent }) => {
      const next = onSaved(saved, sent);
      setDraft((current) => withTyped(next, sent, current));
      setSavedDraft(next);
    },
    onError: async (failure, { sent }) => {
      setErrors(refused(codeOf(failure)) ?? {});
      await onFailed?.(failure, sent);
    },
    networkMode,
    onSettled: flight.end,
  });
  useRecheckWhenLost(error);
  const change: ChangeField<Draft> = useCallback((field, value) => {
    setDraft((current) => ({ ...current, [field]: value }));
  }, []);
  const patch = useCallback((fields: Partial<Draft>) => {
    setDraft((current) => ({ ...current, ...fields }));
  }, []);
  const submit = (event: SubmitEvent<HTMLFormElement>): void => {
    event.preventDefault();
    if (!flight.begin()) {
      return;
    }
    const checked = check(draft);
    reset();
    // What the last save came to is no longer the news, whatever this one comes to.
    setSavedDraft(undefined);
    setErrors(checked.errors);
    if (checked.input === undefined) {
      flight.end();
      return;
    }
    mutate({ input: checked.input, sent: draft });
  };
  const isElsewhere = error === null || refused(codeOf(error)) !== undefined || isStudioSwitch(error);
  return {
    draft,
    change,
    patch,
    errors,
    formError: isElsewhere ? undefined : agendaFailureMessage(error, () => failed(error)),
    saved: !isPending && draft === savedDraft,
    savedValue: data,
    isPending,
    submit,
    fieldsRef: useFocusFault(errors),
  };
}

export type { ChangeField, Checked, DraftForm, DraftFormOptions };
export { useDraftForm, useSetField };
