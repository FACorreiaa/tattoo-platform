import { X } from "lucide-react";
import type { ReactElement } from "react";
import { useCallback, useId } from "react";

import { m } from "@/paraglide/messages.js";
import { Button } from "@/ui/Button.tsx";
import { ErrorIcon } from "@/ui/ErrorNote.tsx";
import { TimeField } from "@/ui/TimeField.tsx";

import type { RangeDraft } from "./weekForm.ts";

interface RangeFieldsProps {
  range: RangeDraft;
  /** Names the day and which of its ranges this is: the button shows only an icon. */
  removeLabel: string;
  error: string | undefined;
  onChange: (range: RangeDraft) => void;
  onRemove: (key: string) => void;
}

/** One opening: from, to, and the button that takes it away. What is wrong is said once, under both fields. */
function RangeFields({ range, removeLabel, error, onChange, onRemove }: RangeFieldsProps): ReactElement {
  const id = useId();
  const errorId = error === undefined ? undefined : id;
  const setStart = useCallback(
    (start: string) => {
      onChange({ ...range, start });
    },
    [onChange, range],
  );
  const setEnd = useCallback(
    (end: string) => {
      onChange({ ...range, end });
    },
    [onChange, range],
  );
  const remove = useCallback(() => {
    onRemove(range.key);
  }, [onRemove, range.key]);
  return (
    <div data-range className="flex w-full flex-col gap-2">
      <div className="flex items-end gap-3">
        <TimeField
          label={m.agenda_range_start()}
          value={range.start}
          onChange={setStart}
          errorId={errorId}
          className="min-w-0 flex-1"
        />
        <TimeField
          label={m.agenda_range_end()}
          value={range.end}
          onChange={setEnd}
          errorId={errorId}
          className="min-w-0 flex-1"
        />
        <Button aria-label={removeLabel} className="size-11 px-0" onPress={remove}>
          <X aria-hidden="true" className="size-5" />
        </Button>
      </div>
      {error === undefined ? undefined : (
        <p className="flex items-start gap-2 text-sm text-destructive">
          <ErrorIcon />
          <span id={id}>{error}</span>
        </p>
      )}
    </div>
  );
}

export { RangeFields };
