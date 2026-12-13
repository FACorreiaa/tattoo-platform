import type { CalendarDate } from "@internationalized/date";
import { getLocalTimeZone, today } from "@internationalized/date";
import type { UseMutationResult } from "@tanstack/react-query";
import { useMutation } from "@tanstack/react-query";
import type { SubmitEvent } from "react";
import { useCallback, useMemo, useState } from "react";
import type { DateValue } from "react-aria-components";

import { codeOf, isStudioSwitch } from "@/lib/apiFailure.ts";
import { m } from "@/paraglide/messages.js";

import { parseEuros } from "./vipFormat.ts";
import type { ClientEvent, ClientEventInput, ClientEventKind } from "./vipQueries.ts";
import { recordEvent, takesValue, useRefreshAfterWrite, vipFailureMessage } from "./vipQueries.ts";

const MAX_NOTE = 200;
/** A day in the past is stored at noon on the viewer's calendar, clear of any zone's midnight. */
const NOON = 12;

type Field = "value" | "date" | "note";
type FieldErrors = Partial<Record<Field, string>>;

const FIELD_TEXTS: Readonly<Record<Field, () => string>> = {
  value: () => m.record_value_invalid(),
  date: () => m.record_date_invalid(),
  note: () => m.record_note_invalid(),
};

/** The API refusals that belong to one field, said under it rather than below the form. */
const FIELD_OF_CODE: Readonly<Record<string, Field>> = {
  invalid_event_value: "value",
  event_in_future: "date",
  invalid_event_note: "note",
};

interface Draft {
  kind: ClientEventKind;
  value: string;
  date: DateValue | null;
  note: string;
}

/** What is wrong with each field of `draft`, as the API would refuse it; empty when it can be sent. */
function problems(draft: Draft, now: CalendarDate): FieldErrors {
  const found: FieldErrors = {};
  if (takesValue(draft.kind) && draft.value.trim() !== "" && parseEuros(draft.value) === undefined) {
    found.value = FIELD_TEXTS.value();
  }
  if (draft.date === null || draft.date.compare(now) > 0) {
    found.date = FIELD_TEXTS.date();
  }
  if (draft.note.trim().length > MAX_NOTE) {
    found.note = FIELD_TEXTS.note();
  }
  return found;
}

/** The body for `draft`: cents only for a kind that takes them (0 otherwise), no date for today, no blank note. */
function toInput(draft: Draft, now: CalendarDate): ClientEventInput {
  const valueCents = takesValue(draft.kind) ? (parseEuros(draft.value) ?? 0) : 0;
  const { date } = draft;
  const past = date !== null && date.compare(now) < 0;
  const note = draft.note.trim();
  return {
    kind: draft.kind,
    valueCents,
    ...(past ? { occurredAt: new Date(date.year, date.month - 1, date.day, NOON).toISOString() } : {}),
    ...(note === "" ? {} : { note }),
  };
}

/** A refusal the API gave that no field owns, in words; undefined for none or a studio switched elsewhere. */
function failureOf(error: Error | null): string | undefined {
  if (error === null || isStudioSwitch(error) || FIELD_OF_CODE[codeOf(error) ?? ""] !== undefined) {
    return undefined;
  }
  return vipFailureMessage(error, () => m.record_failed());
}

type RecordMutation = UseMutationResult<ClientEvent, Error, ClientEventInput>;

function useRecord(studioSlug: string, clientId: string): RecordMutation {
  const refresh = useRefreshAfterWrite(studioSlug);
  return useMutation({ mutationFn: (input) => recordEvent(clientId, input), onSuccess: refresh });
}

interface RecordForm {
  draft: Draft;
  change: (patch: Partial<Draft>) => void;
  submit: (event: SubmitEvent<HTMLFormElement>) => void;
  /** Each field's problem: from the checks once a send was tried, or from the API's refusal. */
  errors: FieldErrors;
  /** A refusal no field owns. */
  failure: string | undefined;
  record: RecordMutation;
}

/** The draft, its checks once a send was tried, and the send; a saved activity clears all but the kind. */
function useRecordForm(studioSlug: string, clientId: string): RecordForm {
  const now = useMemo(() => today(getLocalTimeZone()), []);
  const blank = useMemo<Draft>(() => ({ kind: "session", value: "", date: now, note: "" }), [now]);
  const [draft, setDraft] = useState<Draft>(blank);
  const [checked, setChecked] = useState(false);
  const record = useRecord(studioSlug, clientId);
  const { mutate, reset } = record;
  const change = useCallback(
    (patch: Partial<Draft>) => {
      setDraft((current) => ({ ...current, ...patch }));
      reset();
    },
    [reset],
  );
  const submit = useCallback(
    (event: SubmitEvent<HTMLFormElement>) => {
      event.preventDefault();
      setChecked(true);
      if (Object.keys(problems(draft, now)).length === 0) {
        const cleared = (): void => {
          setDraft((current) => ({ ...blank, kind: current.kind }));
          setChecked(false);
        };
        mutate(toInput(draft, now), { onSuccess: cleared });
      }
    },
    [blank, draft, mutate, now],
  );
  const field = FIELD_OF_CODE[codeOf(record.error) ?? ""];
  const fromApi: FieldErrors = field === undefined ? {} : { [field]: FIELD_TEXTS[field]() };
  const errors = { ...fromApi, ...(checked ? problems(draft, now) : {}) };
  return { draft, change, submit, errors, failure: failureOf(record.error), record };
}

export type { Draft, RecordForm };
export { useRecordForm };
