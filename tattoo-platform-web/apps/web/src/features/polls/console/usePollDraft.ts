import type { CalendarDate } from "@internationalized/date";
import { useCallback, useRef, useState } from "react";

import type { Draft, DraftErrors, DraftOption, Poll } from "./pollQueries.ts";
import { draftOf } from "./pollQueries.ts";

const EMPTY: Draft = {
  // oxlint-disable-next-line unicorn/no-null -- the date field's contract: null is "no day"
  closesOn: null,
  question: "",
  options: [
    { key: 0, label: "", styleId: "" },
    { key: 1, label: "", styleId: "" },
  ],
};

interface PollDraft {
  draft: Draft;
  errors: DraftErrors;
  setErrors: (errors: DraftErrors) => void;
  changeQuestion: (question: string) => void;
  changeOption: (key: number, change: Partial<DraftOption>) => void;
  addOption: () => void;
  removeOption: (key: number) => void;
  changeClosesOn: (closesOn: CalendarDate | null) => void;
}

/** What each editing step clears from the errors shown: the part of the form it touched. */
function without(errors: DraftErrors, part: keyof DraftErrors): DraftErrors {
  const { [part]: _gone, ...rest } = errors;
  return rest;
}

/** The editor's draft (a new poll's, or a saved one's) and the steps that change it, clearing errors as they go. */
function usePollDraft(poll: Poll | undefined, onEdit: () => void): PollDraft {
  const [draft, setDraft] = useState<Draft>(poll === undefined ? EMPTY : draftOf(poll));
  const [errors, setErrors] = useState<DraftErrors>({});
  const nextKey = useRef(Math.max(...draft.options.map(({ key }) => key)) + 1);
  const changeQuestion = useCallback(
    (question: string) => {
      setDraft((before) => ({ ...before, question }));
      setErrors((before) => without(before, "question"));
      onEdit();
    },
    [onEdit],
  );
  const changeOption = useCallback(
    (key: number, change: Partial<DraftOption>) => {
      setDraft((before) => ({
        ...before,
        options: before.options.map((option) => (option.key === key ? { ...option, ...change } : option)),
      }));
      setErrors((before) => without(before, "labels"));
      onEdit();
    },
    [onEdit],
  );
  const addOption = useCallback(() => {
    const key = nextKey.current;
    nextKey.current += 1;
    setDraft((before) => ({ ...before, options: [...before.options, { key, label: "", styleId: "" }] }));
    setErrors((before) => without(before, "options"));
    onEdit();
  }, [onEdit]);
  const removeOption = useCallback(
    (key: number) => {
      setDraft((before) => ({ ...before, options: before.options.filter((option) => option.key !== key) }));
      setErrors((before) => without(before, "options"));
      onEdit();
    },
    [onEdit],
  );
  const changeClosesOn = useCallback(
    (closesOn: CalendarDate | null) => {
      setDraft((before) => ({ ...before, closesOn }));
      setErrors((before) => without(before, "closesOn"));
      onEdit();
    },
    [onEdit],
  );
  return { draft, errors, setErrors, changeQuestion, changeOption, addOption, removeOption, changeClosesOn };
}

export type { PollDraft };
export { usePollDraft };
