import type { ReactElement } from "react";
import { useCallback, useMemo } from "react";

import { m } from "@/paraglide/messages.js";
import { Button } from "@/ui/Button.tsx";
import { DateField } from "@/ui/DateField.tsx";
import { ErrorNote } from "@/ui/ErrorNote.tsx";
import { Select } from "@/ui/Select.tsx";
import { TextField } from "@/ui/TextField.tsx";

import type { Draft } from "./useRecordForm.ts";
import { useRecordForm } from "./useRecordForm.ts";
import { EVENT_KINDS, KIND_LABELS, takesValue } from "./vipQueries.ts";

interface RecordActivityFormProps {
  studioSlug: string;
  clientId: string;
}

/**
 * Records what the client did: the kind, what they paid (session and shop purchase only, typed in euros
 * and sent as cents), the day (today unless changed) and a note. Any member can record, a guest included.
 */
function RecordActivityForm({ studioSlug, clientId }: RecordActivityFormProps): ReactElement {
  const { draft, change, submit, errors, failure, record } = useRecordForm(studioSlug, clientId);
  const kinds = useMemo(() => EVENT_KINDS.map((kind) => ({ value: kind, label: KIND_LABELS[kind]() })), []);
  const onKind = useCallback(
    (value: string) => {
      change({ kind: EVENT_KINDS.find((kind) => kind === value) ?? "session" });
    },
    [change],
  );
  const onValue = useCallback(
    (value: string) => {
      change({ value });
    },
    [change],
  );
  const onDate = useCallback(
    (date: Draft["date"]) => {
      change({ date });
    },
    [change],
  );
  const onNote = useCallback(
    (note: string) => {
      change({ note });
    },
    [change],
  );
  return (
    <form noValidate onSubmit={submit} className="flex max-w-(--container-prose) flex-col gap-6">
      <div className="grid gap-6 sm:grid-cols-2">
        <Select label={m.record_kind_label()} value={draft.kind} onChange={onKind} options={kinds} />
        {takesValue(draft.kind) ? (
          <TextField
            label={m.record_value_label()}
            description={m.record_value_description()}
            inputMode="decimal"
            autoComplete="off"
            value={draft.value}
            onChange={onValue}
            error={errors.value}
          />
        ) : undefined}
        <DateField label={m.record_date_label()} value={draft.date} onChange={onDate} error={errors.date} />
      </div>
      <TextField label={m.record_note_label()} value={draft.note} onChange={onNote} error={errors.note} />
      {failure === undefined ? undefined : <ErrorNote>{failure}</ErrorNote>}
      <div className="flex flex-wrap items-center gap-4">
        <Button type="submit" variant="primary" isPending={record.isPending}>
          {m.record_submit()}
        </Button>
        {record.isSuccess ? <output className="text-sm text-muted-foreground">{m.record_saved()}</output> : undefined}
      </div>
    </form>
  );
}

export type { RecordActivityFormProps };
export { RecordActivityForm };
