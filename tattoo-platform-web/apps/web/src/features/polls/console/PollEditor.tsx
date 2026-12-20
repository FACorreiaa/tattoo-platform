import { useMutation, useQueryClient } from "@tanstack/react-query";
import type { ReactElement, SubmitEvent } from "react";
import { useCallback } from "react";

import { codeOf, isStudioSwitch } from "@/lib/apiFailure.ts";
import { m } from "@/paraglide/messages.js";
import { Button } from "@/ui/Button.tsx";
import { ErrorNote } from "@/ui/ErrorNote.tsx";
import { TextField } from "@/ui/TextField.tsx";

import { PollOptions } from "./PollOptions.tsx";
import type { Poll, PollInput } from "./pollQueries.ts";
import { createPoll, pollFailureMessage, pollsKey, toInput, updatePoll, validateDraft } from "./pollQueries.ts";
import { usePollDraft } from "./usePollDraft.ts";

interface Refused {
  question?: string;
  options?: string;
  general?: string;
}

/** What the API refused, said where it belongs: the question's, the list's, or a note under the form. */
function serverErrors(error: Error | null): Refused {
  if (error === null || isStudioSwitch(error)) {
    return {};
  }
  const said = pollFailureMessage(error, () => m.poll_save_failed());
  const code = codeOf(error);
  if (code === "invalid_poll_question") {
    return { question: said };
  }
  return code === "invalid_poll_options" ? { options: said } : { general: said };
}

interface PollEditorProps {
  studioSlug: string;
  /** The draft to change; without it, a new poll. Only a draft can be edited. */
  poll?: Poll | undefined;
  onSaved: (poll: Poll) => void;
  onCancel?: (() => void) | undefined;
}

/**
 * The poll's question and its 2 to 6 options, each with an optional style. It checks the API's rules first
 * and sends nothing while one is broken. An update replaces the poll, so the closing time it had goes back.
 */
function PollEditor({ studioSlug, poll, onSaved, onCancel }: PollEditorProps): ReactElement {
  const queryClient = useQueryClient();
  const save = useMutation({
    mutationFn: (input: PollInput) => (poll === undefined ? createPoll(input) : updatePoll(poll.id, input)),
    onSuccess: async (saved) => {
      await queryClient.invalidateQueries({ queryKey: pollsKey(studioSlug) });
      onSaved(saved);
    },
  });
  const { mutate, reset } = save;
  const { draft, errors, setErrors, changeQuestion, changeOption, addOption, removeOption } = usePollDraft(poll, reset);
  const submit = useCallback(
    (event: SubmitEvent<HTMLFormElement>) => {
      event.preventDefault();
      const found = validateDraft(draft);
      setErrors(found);
      if (Object.keys(found).length === 0) {
        mutate(toInput(draft, poll?.closesAt));
      }
    },
    [draft, mutate, poll?.closesAt, setErrors],
  );
  const refused = serverErrors(save.error);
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
      {refused.general === undefined ? undefined : <ErrorNote>{refused.general}</ErrorNote>}
      <div className="flex flex-wrap gap-3">
        <Button type="submit" variant="primary" isPending={save.isPending}>
          {poll === undefined ? m.poll_editor_create() : m.poll_editor_save()}
        </Button>
        {onCancel === undefined ? undefined : <Button onPress={onCancel}>{m.common_cancel()}</Button>}
      </div>
    </form>
  );
}

export { PollEditor };
