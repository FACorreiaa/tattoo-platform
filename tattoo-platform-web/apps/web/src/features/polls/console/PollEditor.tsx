import type { ReactElement, SubmitEvent } from "react";
import { useCallback } from "react";

import { m } from "@/paraglide/messages.js";
import { Button } from "@/ui/Button.tsx";
import { DateField } from "@/ui/DateField.tsx";
import { ErrorNote } from "@/ui/ErrorNote.tsx";
import { TextField } from "@/ui/TextField.tsx";

import { PollOptions } from "./PollOptions.tsx";
import type { Poll } from "./pollQueries.ts";
import { toInput, validateDraft } from "./pollQueries.ts";
import { usePollDraft } from "./usePollDraft.ts";
import { usePollSave } from "./usePollSave.ts";

interface PollEditorProps {
  studioSlug: string;
  /** The draft to change; without it, a new poll. Only a draft can be edited. */
  poll?: Poll | undefined;
  onSaved?: ((poll: Poll) => void) | undefined;
  /** True once something was changed, false once all of it is saved. */
  onUnsavedChange?: ((isUnsaved: boolean) => void) | undefined;
  onCancel?: (() => void) | undefined;
}

/**
 * The poll's question, its 2 to 6 options, each with an optional style, and an optional last day to vote. It checks
 * the API's rules first and sends nothing while one is broken, or while the day is only part-typed.
 */
function PollEditor({ studioSlug, poll, onSaved, onUnsavedChange, onCancel }: PollEditorProps): ReactElement {
  const { mutate, reset, isPending, refused } = usePollSave(studioSlug, poll?.id, onSaved);
  const edited = useCallback(() => {
    reset();
    onUnsavedChange?.(true);
  }, [onUnsavedChange, reset]);
  const { draft, errors, setErrors, changeQuestion, changeOption, addOption, removeOption, changeClosesOn } =
    usePollDraft(poll, edited);
  const submit = useCallback(
    (event: SubmitEvent<HTMLFormElement>) => {
      event.preventDefault();
      const found = validateDraft(draft);
      // The only thing the browser itself can find wrong here is a day that is not a whole one.
      if (!event.currentTarget.checkValidity()) {
        found.closesOn = m.poll_error_closes_on_partial();
      }
      setErrors(found);
      if (Object.keys(found).length === 0) {
        // An edit made while this is on its way calls `reset`, and then this is not called: that edit is not saved.
        mutate(toInput(draft), { onSuccess: () => onUnsavedChange?.(false) });
      }
    },
    [draft, mutate, onUnsavedChange, setErrors],
  );
  return (
    <form noValidate onSubmit={submit} className="flex max-w-(--container-prose) flex-col gap-6">
      <TextField
        label={m.poll_editor_question_label()}
        description={m.poll_editor_question_hint()}
        value={draft.question}
        onChange={changeQuestion}
        error={errors.question ?? refused.question}
      />
      <PollOptions
        studioSlug={studioSlug}
        options={draft.options}
        labelErrors={errors.labels}
        error={errors.options ?? refused.options}
        onChange={changeOption}
        onAdd={addOption}
        onRemove={removeOption}
      />
      <DateField
        label={m.poll_editor_closes_on_label()}
        description={m.poll_editor_closes_on_hint()}
        value={draft.closesOn}
        onChange={changeClosesOn}
        onPartial={edited}
        error={errors.closesOn ?? refused.closesOn}
      />
      {refused.general === undefined ? undefined : <ErrorNote>{refused.general}</ErrorNote>}
      <div className="flex flex-wrap gap-3">
        <Button type="submit" variant="primary" isPending={isPending}>
          {poll === undefined ? m.poll_editor_create() : m.poll_editor_save()}
        </Button>
        {onCancel === undefined ? undefined : <Button onPress={onCancel}>{m.common_cancel()}</Button>}
      </div>
    </form>
  );
}

export { PollEditor };
